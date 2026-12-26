package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/Xeei/PersonalSpace/internal/freshness"
	"github.com/Xeei/PersonalSpace/internal/github"
)

// ownerTokenProblem is the error for a configured owner whose token is missing
// or refused: the owner has to store one with auth github.
type ownerTokenProblem struct {
	owner string
	err   error // github.ErrNotSetUp or github.ErrTokenRefused
}

func (e ownerTokenProblem) Error() string { return fmt.Sprintf("GitHub owner %q: %v", e.owner, e.err) }

func (e ownerTokenProblem) message() string {
	if errors.Is(e.err, github.ErrTokenRefused) {
		return fmt.Sprintf("GitHub refused the token for “%s”", e.owner)
	}
	return fmt.Sprintf("No GitHub token for “%s”", e.owner)
}

// githubLists is the cache in front of every configured owner's GitHub. The
// GitHub Widget and the Chat share one, so together they ask at most once a minute.
type githubLists = freshness.Freshness[[]github.OwnerLists]

func newGitHubLists(opts Options) *githubLists {
	return freshness.New(func(ctx context.Context) ([]github.OwnerLists, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
		defer cancel()
		// Every owner is asked, so a missing token is reported even when
		// another owner's GitHub fails.
		all := make([]github.OwnerLists, 0, len(opts.GitHub))
		var failed error
		for _, o := range opts.GitHub {
			l, err := o.Source.Lists(ctx)
			switch {
			case errors.Is(err, github.ErrNotSetUp):
				return nil, ownerTokenProblem{o.Name, github.ErrNotSetUp}
			case errors.Is(err, github.ErrTokenRefused):
				return nil, ownerTokenProblem{o.Name, github.ErrTokenRefused}
			case err != nil:
				log.Printf("github %s: %v", o.Name, err)
				if failed == nil {
					failed = err
				}
			default:
				all = append(all, github.OwnerLists{Owner: o.Name, Lists: l})
			}
		}
		if failed != nil {
			return nil, failed
		}
		return all, nil
	}, opts.Now)
}

// githubHandler serves the GitHub Widget: what needs the owner across every
// configured GitHub owner.
func githubHandler(opts Options, lists *githubLists) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(opts.GitHub) == 0 {
			// Nothing to ask GitHub about: the owners are listed in the config file.
			writeJSON(w, http.StatusOK, envelope{State: stateUnavailable, Problem: &problem{
				Message: "No GitHub owners in the config file",
			}})
			return
		}
		res := lists.Get(r.Context())
		var token ownerTokenProblem
		if errors.As(res.Err, &token) {
			writeJSON(w, http.StatusOK, envelope{State: stateUnavailable, NextRetryAt: &res.NextRetryAt, Problem: &problem{
				Message: token.message(),
				Command: "personalspace auth github --owner " + token.owner,
			}})
			return
		}
		if !res.HasValue {
			writeJSON(w, http.StatusOK, envelope{State: stateUnavailable, NextRetryAt: &res.NextRetryAt})
			return
		}
		view := github.BuildView(res.Value, opts.Now())
		env := envelope{State: stateLoaded, FetchedAt: &res.FetchedAt, Data: view}
		switch {
		case res.Err != nil:
			env.State, env.NextRetryAt = stateStale, &res.NextRetryAt
		case github.Empty(view):
			env.State = stateEmpty
		}
		writeJSON(w, http.StatusOK, env)
	})
}
