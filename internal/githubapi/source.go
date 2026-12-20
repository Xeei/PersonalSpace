// Package githubapi is GitHub as a Source: a thin adapter over the GitHub REST
// API, read with one fine-grained, read-only token per owner.
package githubapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"time"

	"github.com/Xeei/PersonalSpace/internal/github"
	"github.com/Xeei/PersonalSpace/internal/secrets"
)

const apiURL = "https://api.github.com"

// tokenKey is the Keychain key of an owner's token.
func tokenKey(owner string) string { return "github-token:" + owner }

// SaveToken stores an owner's token in the secret store.
func SaveToken(store secrets.Store, owner, token string) error {
	return store.Set(tokenKey(owner), token)
}

// Source is one owner's GitHub. It reads the owner's token from the secret
// store on each call, so a token stored while the Dashboard runs takes effect
// without a restart.
type Source struct {
	Owner string
	Store secrets.Store
	// HTTP is the client for API calls; nil means http.DefaultClient.
	HTTP *http.Client
}

var _ github.Source = (*Source)(nil)

// Lists returns the owner's review requests, the owner's open pull requests
// with the CI results on their latest commit, and open issues assigned to the
// owner, all in repositories of Owner.
func (s *Source) Lists(ctx context.Context) (github.Lists, error) {
	token, err := s.Store.Get(tokenKey(s.Owner))
	if errors.Is(err, secrets.ErrNotFound) {
		return github.Lists{}, fmt.Errorf("owner %q: %w", s.Owner, github.ErrNotSetUp)
	}
	if err != nil {
		return github.Lists{}, err
	}
	c := client{http: s.HTTP, token: token}
	if c.http == nil {
		c.http = http.DefaultClient
	}

	var lists github.Lists
	scope := " archived:false user:" + s.Owner
	if lists.ReviewRequests, err = c.search(ctx, "is:pr is:open review-requested:@me"+scope); err != nil {
		return github.Lists{}, err
	}
	if lists.AssignedIssues, err = c.search(ctx, "is:issue is:open assignee:@me"+scope); err != nil {
		return github.Lists{}, err
	}
	mine, err := c.search(ctx, "is:pr is:open author:@me"+scope)
	if err != nil {
		return github.Lists{}, err
	}
	for _, pr := range mine {
		withCI, err := c.ciResults(ctx, s.Owner, pr)
		if err != nil {
			return github.Lists{}, err
		}
		lists.MyPullRequests = append(lists.MyPullRequests, withCI)
	}
	return lists, nil
}

type client struct {
	http  *http.Client
	token string
}

// searchItem is the part of a search result the Dashboard reads.
type searchItem struct {
	Number        int       `json:"number"`
	Title         string    `json:"title"`
	HTMLURL       string    `json:"html_url"`
	UpdatedAt     time.Time `json:"updated_at"`
	RepositoryURL string    `json:"repository_url"` // https://api.github.com/repos/{owner}/{repo}
}

// search lists the issues and pull requests matching q, up to 100.
func (c client) search(ctx context.Context, q string) ([]github.Issue, error) {
	var page struct {
		Items []searchItem `json:"items"`
	}
	query := url.Values{"q": {q}, "sort": {"updated"}, "order": {"desc"}, "per_page": {"100"}}
	if err := c.get(ctx, "/search/issues?"+query.Encode(), &page); err != nil {
		return nil, fmt.Errorf("searching %q: %w", q, err)
	}
	issues := make([]github.Issue, 0, len(page.Items))
	for _, it := range page.Items {
		issues = append(issues, github.Issue{
			Repository: path.Base(it.RepositoryURL),
			Number:     it.Number,
			Title:      it.Title,
			Link:       it.HTMLURL,
			UpdatedAt:  it.UpdatedAt,
		})
	}
	return issues, nil
}

// ciResults adds the CI results on a pull request's latest commit: its commit
// statuses and its GitHub Actions workflow runs. Check runs from other apps
// need the Checks permission, which fine-grained tokens can't hold.
func (c client) ciResults(ctx context.Context, owner string, pr github.Issue) (github.PullRequest, error) {
	repo := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(pr.Repository)
	out := github.PullRequest{Issue: pr}

	var pull struct {
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := c.get(ctx, fmt.Sprintf("%s/pulls/%d", repo, pr.Number), &pull); err != nil {
		return out, fmt.Errorf("pull request %s#%d: %w", pr.Repository, pr.Number, err)
	}
	sha := pull.Head.SHA

	var status struct {
		Statuses []struct {
			State string `json:"state"`
		} `json:"statuses"`
	}
	if err := c.get(ctx, repo+"/commits/"+sha+"/status", &status); err != nil {
		return out, fmt.Errorf("commit statuses of %s#%d: %w", pr.Repository, pr.Number, err)
	}
	for _, st := range status.Statuses {
		out.Statuses = append(out.Statuses, st.State)
	}

	var runs struct {
		WorkflowRuns []struct {
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"workflow_runs"`
	}
	q := url.Values{"head_sha": {sha}, "per_page": {"100"}}
	if err := c.get(ctx, repo+"/actions/runs?"+q.Encode(), &runs); err != nil {
		return out, fmt.Errorf("workflow runs of %s#%d: %w", pr.Repository, pr.Number, err)
	}
	for _, run := range runs.WorkflowRuns {
		out.WorkflowRuns = append(out.WorkflowRuns, github.WorkflowRun{Status: run.Status, Conclusion: run.Conclusion})
	}
	return out, nil
}

// get calls a GitHub API path and decodes its JSON answer into v.
func (c client) get(ctx context.Context, apiPath string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL+apiPath, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "personalspace")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		// A revoked or expired token: the owner needs to store a new one.
		return github.ErrTokenRefused
	}
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("GitHub API answered %s: %s", res.Status, body)
	}
	return json.NewDecoder(res.Body).Decode(v)
}
