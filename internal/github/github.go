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
	AssignedIssues []AssignedIssue
	// Contributions is the contribution calendar when the owner is a user
	// account (my personal account), as GitHub reports it; nil for an
	// organization.
	Contributions []ContributionCount
}

// ContributionCount is how many contributions GitHub counts on one day.
type ContributionCount struct {
	// Date is the day as GitHub writes it: "2026-12-21".
	Date  string
	Count int
}

// AssignedIssue is an issue assigned to the owner, with the project items it
// has in the GitHub Projects the token can read.
type AssignedIssue struct {
	Issue
	Projects []ProjectItem
}

// ProjectItem is an issue's place in one GitHub Project, as GitHub reports it.
type ProjectItem struct {
	// Project is the project's title.
	Project string
	// Status is the item's Status field, or empty when it has none.
	Status string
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

// View is the GitHub Widget's view, each list merged across owners, most
// recently updated first.
type View struct {
	// PullRequests are review requests and my own pull requests together.
	PullRequests   []PullRequestItem `json:"pullRequests"`
	AssignedIssues []IssueItem       `json:"assignedIssues"`
	// Contributions is my contribution graph: one day for each of the past
	// year's days, oldest first, ending today. Empty when no configured owner
	// is a user account.
	Contributions []ContributionDay `json:"contributions"`
}

// ContributionDay is one cell of the contribution graph.
type ContributionDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
	// Level is the cell's shade: 0 for no contributions, then 1 to 4 by the
	// quartile of the year's active days the count falls in.
	Level int `json:"level"`
}

// Item is what every issue and pull request in the Widget has.
type Item struct {
	Owner      string    `json:"owner"`
	Repository string    `json:"repository"`
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	Link       string    `json:"link"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// PullRequestItem is a pull request in the Widget, tagged with why it's there.
type PullRequestItem struct {
	Item
	Role Role `json:"role"`
	// CIStatus is set when Role is RoleMine.
	CIStatus CIStatus `json:"ciStatus,omitempty"`
}

// Role says why a pull request is in the Widget.
type Role string

const (
	// RoleReview is a pull request where my review is requested.
	RoleReview Role = "review"
	// RoleMine is one of my own pull requests.
	RoleMine Role = "mine"
)

// IssueItem is an issue assigned to me, with its status in each project.
type IssueItem struct {
	Item
	ProjectStatuses []ProjectStatus `json:"projectStatuses"`
}

// ProjectStatus is an issue's Status in one GitHub Project.
type ProjectStatus struct {
	Project string `json:"project"`
	Status  string `json:"status"`
}

// CIStatus is a pull request's combined CI status.
type CIStatus string

const (
	CIPassing CIStatus = "passing"
	CIFailing CIStatus = "failing"
	CIPending CIStatus = "pending"
	CINone    CIStatus = "none"
)

// BuildView merges every owner's lists into the Widget's view, with the
// contribution graph for the past year up to now's day, in now's time zone.
func BuildView(owners []OwnerLists, now time.Time) View {
	v := View{PullRequests: []PullRequestItem{}, AssignedIssues: []IssueItem{}, Contributions: []ContributionDay{}}
	for _, o := range owners {
		if o.Lists.Contributions != nil && len(v.Contributions) == 0 {
			v.Contributions = contributionGraph(o.Lists.Contributions, now)
		}
		for _, review := range o.Lists.ReviewRequests {
			v.PullRequests = append(v.PullRequests, PullRequestItem{Item: item(o.Owner, review), Role: RoleReview})
		}
		for _, pr := range o.Lists.MyPullRequests {
			v.PullRequests = append(v.PullRequests, PullRequestItem{Item: item(o.Owner, pr.Issue), Role: RoleMine, CIStatus: ciStatus(pr)})
		}
		for _, assigned := range o.Lists.AssignedIssues {
			v.AssignedIssues = append(v.AssignedIssues, IssueItem{Item: item(o.Owner, assigned.Issue), ProjectStatuses: projectStatuses(assigned.Projects)})
		}
	}
	slices.SortStableFunc(v.PullRequests, func(a, b PullRequestItem) int { return newestFirst(a.Item, b.Item) })
	slices.SortStableFunc(v.AssignedIssues, func(a, b IssueItem) int { return newestFirst(a.Item, b.Item) })
	return v
}

// contributionGraph is the past year of contributions ending on now's day:
// 365 days (366 after a 29 February), a day GitHub didn't report counting 0.
func contributionGraph(counts []ContributionCount, now time.Time) []ContributionDay {
	byDate := make(map[string]int, len(counts))
	for _, c := range counts {
		byDate[c.Date] += c.Count
	}
	y, m, d := now.Date()
	today := time.Date(y, m, d, 12, 0, 0, 0, time.UTC) // noon: date arithmetic only
	first := today.AddDate(-1, 0, 1)
	days := []ContributionDay{}
	var active []int
	for day := first; !day.After(today); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		days = append(days, ContributionDay{Date: date, Count: byDate[date]})
		if byDate[date] > 0 {
			active = append(active, byDate[date])
		}
	}
	slices.Sort(active)
	for i := range days {
		days[i].Level = contributionLevel(days[i].Count, active)
	}
	return days
}

// contributionLevel shades a day's count by the quartiles of the year's days
// with any contributions, sorted: 0 for none, then 1 to 4 from the quietest
// quarter to the busiest, so one very busy day doesn't flatten the rest.
func contributionLevel(count int, active []int) int {
	if count <= 0 {
		return 0
	}
	n := len(active)
	switch {
	case count <= active[n/4]:
		return 1
	case count <= active[n/2]:
		return 2
	case count <= active[3*n/4]:
		return 3
	default:
		return 4
	}
}

func newestFirst(a, b Item) int { return b.UpdatedAt.Compare(a.UpdatedAt) }

// projectStatuses keeps the projects where the issue has a Status.
func projectStatuses(projects []ProjectItem) []ProjectStatus {
	out := []ProjectStatus{}
	for _, p := range projects {
		if p.Status != "" {
			out = append(out, ProjectStatus{Project: p.Project, Status: p.Status})
		}
	}
	return out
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

// Empty reports whether nothing needs the owner: both lists are empty.
func Empty(v View) bool {
	return len(v.PullRequests) == 0 && len(v.AssignedIssues) == 0
}
