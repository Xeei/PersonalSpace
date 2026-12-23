// Package githubapi is GitHub as a Source: a thin adapter over the GitHub REST
// API, read with one fine-grained, read-only token per owner.
package githubapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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
// owner, all in repositories of Owner; and when Owner is a user account, its
// contribution calendar.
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
	if lists.AssignedIssues, err = c.assignedIssues(ctx, "is:issue is:open assignee:@me"+scope); err != nil {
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
	if lists.Contributions, err = c.contributions(ctx, s.Owner); err != nil {
		return github.Lists{}, err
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

// assignedIssuesQuery finds issues with the Status of each project item they
// have. The REST API has no project fields, so this one call uses GraphQL.
const assignedIssuesQuery = `query($q: String!) {
  search(query: $q, type: ISSUE, first: 100) {
    nodes {
      ... on Issue {
        number
        title
        url
        updatedAt
        repository { name }
        projectItems(first: 20) {
          nodes {
            project { title }
            status: fieldValueByName(name: "Status") {
              ... on ProjectV2ItemFieldSingleSelectValue { name }
            }
          }
        }
      }
    }
  }
}`

// assignedIssues lists the issues matching q, up to 100, with their project
// statuses. Fine-grained tokens can read organization projects with the
// Projects permission but never projects owned by a user account; GitHub
// answers those parts with errors next to the data, so the issues still show,
// without the statuses it refused.
func (c client) assignedIssues(ctx context.Context, q string) ([]github.AssignedIssue, error) {
	var res struct {
		Data struct {
			Search *struct {
				Nodes []*struct {
					Number     int       `json:"number"`
					Title      string    `json:"title"`
					URL        string    `json:"url"`
					UpdatedAt  time.Time `json:"updatedAt"`
					Repository struct {
						Name string `json:"name"`
					} `json:"repository"`
					ProjectItems struct {
						Nodes []*struct {
							Project *struct {
								Title string `json:"title"`
							} `json:"project"`
							Status *struct {
								Name string `json:"name"`
							} `json:"status"`
						} `json:"nodes"`
					} `json:"projectItems"`
				} `json:"nodes"`
			} `json:"search"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	// GraphQL search has no sort argument: the qualifier keeps the 100 most
	// recently updated, as the REST search does.
	body := map[string]any{"query": assignedIssuesQuery, "variables": map[string]string{"q": q + " sort:updated-desc"}}
	if err := c.do(ctx, http.MethodPost, "/graphql", body, &res); err != nil {
		return nil, fmt.Errorf("searching %q: %w", q, err)
	}
	if res.Data.Search == nil {
		return nil, fmt.Errorf("searching %q: GitHub GraphQL answered %v", q, res.Errors)
	}
	for _, e := range res.Errors {
		// Typically a project the token can't read; the issues still show.
		log.Printf("github: GraphQL search %q answered with an error next to its data: %s", q, e.Message)
	}

	issues := make([]github.AssignedIssue, 0, len(res.Data.Search.Nodes))
	for _, n := range res.Data.Search.Nodes {
		if n == nil {
			continue // an issue GitHub answered with an error instead
		}
		is := github.AssignedIssue{Issue: github.Issue{
			Repository: n.Repository.Name,
			Number:     n.Number,
			Title:      n.Title,
			Link:       n.URL,
			UpdatedAt:  n.UpdatedAt,
		}}
		for _, item := range n.ProjectItems.Nodes {
			if item == nil || item.Project == nil {
				continue // a project the token can't read comes back empty
			}
			p := github.ProjectItem{Project: item.Project.Title}
			if item.Status != nil {
				p.Status = item.Status.Name
			}
			is.Projects = append(is.Projects, p)
		}
		issues = append(issues, is)
	}
	return issues, nil
}

// contributionsQuery reads an owner's contribution calendar for the past year,
// which only a user account has: an organization answers with no fields.
const contributionsQuery = `query($owner: String!) {
  repositoryOwner(login: $owner) {
    ... on User {
      contributionsCollection {
        contributionCalendar {
          weeks { contributionDays { date contributionCount } }
        }
      }
    }
  }
}`

// contributions returns the owner's contribution calendar, or nil when the
// owner is an organization.
func (c client) contributions(ctx context.Context, owner string) ([]github.ContributionCount, error) {
	var res struct {
		Data struct {
			RepositoryOwner *struct {
				ContributionsCollection *struct {
					ContributionCalendar struct {
						Weeks []struct {
							ContributionDays []struct {
								Date              string `json:"date"`
								ContributionCount int    `json:"contributionCount"`
							} `json:"contributionDays"`
						} `json:"weeks"`
					} `json:"contributionCalendar"`
				} `json:"contributionsCollection"`
			} `json:"repositoryOwner"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	body := map[string]any{"query": contributionsQuery, "variables": map[string]string{"owner": owner}}
	if err := c.do(ctx, http.MethodPost, "/graphql", body, &res); err != nil {
		return nil, fmt.Errorf("contributions of %q: %w", owner, err)
	}
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("contributions of %q: GitHub GraphQL answered %v", owner, res.Errors)
	}
	if res.Data.RepositoryOwner == nil || res.Data.RepositoryOwner.ContributionsCollection == nil {
		return nil, nil // an organization
	}
	days := []github.ContributionCount{} // not nil: a user with no contributions is still a user
	for _, w := range res.Data.RepositoryOwner.ContributionsCollection.ContributionCalendar.Weeks {
		for _, d := range w.ContributionDays {
			days = append(days, github.ContributionCount{Date: d.Date, Count: d.ContributionCount})
		}
	}
	return days, nil
}

// get calls a GitHub REST API path and decodes its JSON answer into v.
func (c client) get(ctx context.Context, apiPath string, v any) error {
	return c.do(ctx, http.MethodGet, apiPath, nil, v)
}

// do calls the GitHub API, sending body as JSON when it isn't nil, and decodes
// the JSON answer into v. Only GraphQL queries are POSTed: nothing here writes.
func (c client) do(ctx context.Context, method, apiPath string, body, v any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiURL+apiPath, reqBody)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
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
