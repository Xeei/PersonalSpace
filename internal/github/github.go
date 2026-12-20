// Package github is the GitHub Widget: what needs the owner across every
// configured GitHub owner (their own account and each included organization).
package github

import (
	"context"
	"errors"
	"slices"
	"time"
)

var (
	// ErrNotSetUp means a configured owner has no token stored yet.
	ErrNotSetUp = errors.New("no GitHub token for this owner")
	// ErrTokenRefused means GitHub refused an owner's token: it expired or was revoked.
	ErrTokenRefused = errors.New("GitHub refused the token")
)

// Source is GitHub as seen with one owner's token. There is one per configured
// owner; every list is limited to that owner's repositories.
type Source interface {
	Lists(ctx context.Context) (Lists, error)
}

// Owner is a configured GitHub owner and the Source built with its token.
type Owner struct {
	Name   string
	Source Source
}

// Lists is what one owner's Source returns.
type Lists struct {
	// ReviewRequests are open pull requests where the owner's review is requested.
	ReviewRequests []Issue
	// MyPullRequests are the owner's own open pull requests.
	MyPullRequests []PullRequest
	// AssignedIssues are open issues assigned to the owner.
	AssignedIssues []Issue
}

// Issue is an issue or pull request as GitHub lists it.
type Issue struct {
	// Repository is the repository's name, without its owner.
	Repository string
	Number     int
	Title      string
	Link       string
	UpdatedAt  time.Time
}

// PullRequest is one of the owner's pull requests with the CI results on its
// latest commit, as GitHub reports them.
type PullRequest struct {
	Issue
	// Statuses are the commit statuses' states: success, pending, failure or error.
	Statuses []string
	// WorkflowRuns are the GitHub Actions runs on the commit.
	WorkflowRuns []WorkflowRun
}

// WorkflowRun is a GitHub Actions run as GitHub reports it.
type WorkflowRun struct {
	// Status is completed, or queued, in_progress, waiting and the like.
	Status string
	// Conclusion, once completed, is success, failure, cancelled, skipped and the like.
	Conclusion string
}

// OwnerLists is one configured owner's lists, as its Source returned them.
type OwnerLists struct {
	Owner string
	Lists Lists
}

// View is the GitHub Widget's view: each list merged across owners, most
// recently updated first.
type View struct {
	ReviewRequests []Item `json:"reviewRequests"`
	MyPullRequests []Item `json:"myPullRequests"`
	AssignedIssues []Item `json:"assignedIssues"`
}

// Item is one issue or pull request in the Widget.
type Item struct {
	Owner      string    `json:"owner"`
	Repository string    `json:"repository"`
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	Link       string    `json:"link"`
	UpdatedAt  time.Time `json:"updatedAt"`
	// CIStatus is set on the owner's own pull requests only.
	CIStatus CIStatus `json:"ciStatus,omitempty"`
}

// CIStatus is a pull request's combined CI status.
type CIStatus string

const (
	CIPassing CIStatus = "passing"
	CIFailing CIStatus = "failing"
	CIPending CIStatus = "pending"
	CINone    CIStatus = "none"
)

// BuildView merges every owner's lists into the Widget's view.
func BuildView(owners []OwnerLists) View {
	v := View{ReviewRequests: []Item{}, MyPullRequests: []Item{}, AssignedIssues: []Item{}}
	for _, o := range owners {
		for _, review := range o.Lists.ReviewRequests {
			v.ReviewRequests = append(v.ReviewRequests, item(o.Owner, review))
		}
		for _, pr := range o.Lists.MyPullRequests {
			it := item(o.Owner, pr.Issue)
			it.CIStatus = ciStatus(pr)
			v.MyPullRequests = append(v.MyPullRequests, it)
		}
		for _, assigned := range o.Lists.AssignedIssues {
			v.AssignedIssues = append(v.AssignedIssues, item(o.Owner, assigned))
		}
	}
	for _, list := range [][]Item{v.ReviewRequests, v.MyPullRequests, v.AssignedIssues} {
		slices.SortStableFunc(list, func(a, b Item) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	}
	return v
}

func item(owner string, issue Issue) Item {
	return Item{
		Owner:      owner,
		Repository: issue.Repository,
		Number:     issue.Number,
		Title:      issue.Title,
		Link:       issue.Link,
		UpdatedAt:  issue.UpdatedAt,
	}
}

// check is one CI result reduced to what the Widget shows.
type check int

const (
	checkPassed check = iota
	checkPending
	checkFailed
)

// ciStatus combines every CI result on a pull request's latest commit: failing
// if any failed, else pending if any is still running, else passing; none
// without results. Skipped and neutral runs don't count against it.
func ciStatus(pr PullRequest) CIStatus {
	var checks []check
	for _, state := range pr.Statuses {
		switch state {
		case "success":
			checks = append(checks, checkPassed)
		case "pending":
			checks = append(checks, checkPending)
		default: // failure, error
			checks = append(checks, checkFailed)
		}
	}
	for _, run := range pr.WorkflowRuns {
		switch {
		case run.Status != "completed":
			checks = append(checks, checkPending)
		case run.Conclusion == "success" || run.Conclusion == "skipped" || run.Conclusion == "neutral":
			checks = append(checks, checkPassed)
		default: // failure, timed_out, cancelled, action_required, startup_failure, stale
			checks = append(checks, checkFailed)
		}
	}
	switch {
	case len(checks) == 0:
		return CINone
	case slices.Contains(checks, checkFailed):
		return CIFailing
	case slices.Contains(checks, checkPending):
		return CIPending
	default:
		return CIPassing
	}
}

// Empty reports whether nothing needs the owner: all three lists are empty.
func Empty(v View) bool {
	return len(v.ReviewRequests) == 0 && len(v.MyPullRequests) == 0 && len(v.AssignedIssues) == 0
}
