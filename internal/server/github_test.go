package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Xeei/PersonalSpace/internal/github"
)

// fakeGitHub is one owner's github.Source: canned lists or an error. It counts
// its calls, so tests can see when the Dashboard went to GitHub.
type fakeGitHub struct {
	mu    sync.Mutex
	lists github.Lists
	err   error
	calls int
}

func (f *fakeGitHub) set(lists github.Lists, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists, f.err = lists, err
}

func (f *fakeGitHub) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeGitHub) Lists(context.Context) (github.Lists, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.lists, f.err
}

// githubEnvelope is the GitHub endpoint's JSON, as the frontend reads it.
type githubEnvelope struct {
	State       string      `json:"state"`
	FetchedAt   *time.Time  `json:"fetchedAt"`
	NextRetryAt *time.Time  `json:"nextRetryAt"`
	Data        *githubData `json:"data"`
	Problem     *struct {
		Message string `json:"message"`
		Command string `json:"command"`
	} `json:"problem"`
}

type githubData struct {
	PullRequests   []githubItem `json:"pullRequests"`
	AssignedIssues []githubItem `json:"assignedIssues"`
}

type githubItem struct {
	Owner      string    `json:"owner"`
	Repository string    `json:"repository"`
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	Link       string    `json:"link"`
	UpdatedAt  time.Time `json:"updatedAt"`
	// Pull requests only.
	Role     *string `json:"role"`
	CIStatus *string `json:"ciStatus"`
	// Issues only.
	ProjectStatuses *[]projectStatus `json:"projectStatuses"`
}

type projectStatus struct {
	Project string `json:"project"`
	Status  string `json:"status"`
}

func getGitHub(t *testing.T, url string) githubEnvelope {
	t.Helper()
	res, body := get(t, url+"/api/github")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", res.StatusCode, body)
	}
	var env githubEnvelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	return env
}

// issue is an issue or pull request in repo, last updated at updated.
func issue(repo string, number int, title string, updated time.Time) github.Issue {
	return github.Issue{
		Repository: repo,
		Number:     number,
		Title:      title,
		Link:       "https://github.com/" + repo + "/pull/" + title,
		UpdatedAt:  updated,
	}
}

// assigned is an issue assigned to me, on the given project items.
func assigned(is github.Issue, projects ...github.ProjectItem) github.AssignedIssue {
	return github.AssignedIssue{Issue: is, Projects: projects}
}

// mine is one of my pull requests, with no CI results.
func mine(is github.Issue) github.PullRequest {
	return github.PullRequest{Issue: is}
}

func itemTitles(items []githubItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

func TestPullRequestsMergeReviewRequestsAndMineAcrossOwnersByLastUpdate(t *testing.T) {
	personal := &fakeGitHub{lists: github.Lists{
		ReviewRequests: []github.Issue{issue("spotify-gadget-api", 17, "Cache now-playing", at(9, 0))},
		MyPullRequests: []github.PullRequest{mine(issue("personalspace", 3, "Server skeleton", at(14, 0)))},
		AssignedIssues: []github.AssignedIssue{assigned(issue("personalspace", 2, "Design the Dashboard", at(12, 0)))},
	}}
	team := &fakeGitHub{lists: github.Lists{
		ReviewRequests: []github.Issue{
			issue("billing-service", 482, "Add idempotency keys", at(13, 0)),
			issue("web-app", 1290, "Move the settings page", at(8, 0)),
		},
		MyPullRequests: []github.PullRequest{mine(issue("web-app", 1284, "Fix time zone offset", at(11, 0)))},
		AssignedIssues: []github.AssignedIssue{assigned(issue("billing-service", 455, "Refund emails sent twice", at(10, 0)))},
	}}
	srv := startServerWith(t, serverDeps{github: []github.Owner{
		{Name: "xeei", Source: personal},
		{Name: "team", Source: team},
	}})

	env := getGitHub(t, srv.URL)

	if env.State != "loaded" {
		t.Fatalf("state = %q, want loaded", env.State)
	}
	if !env.FetchedAt.Equal(at(14, 12)) {
		t.Errorf("fetchedAt = %v, want 14:12", env.FetchedAt)
	}
	assertTitles(t, "pullRequests", env.Data.PullRequests,
		"Server skeleton", "Add idempotency keys", "Fix time zone offset", "Cache now-playing", "Move the settings page")
	var roles []string
	for _, pr := range env.Data.PullRequests {
		roles = append(roles, deref(pr.Role))
	}
	if want := []string{"mine", "review", "mine", "review", "review"}; !slices.Equal(roles, want) {
		t.Errorf("roles = %q, want %q", roles, want)
	}
	assertTitles(t, "assignedIssues", env.Data.AssignedIssues,
		"Design the Dashboard", "Refund emails sent twice")

	review := env.Data.PullRequests[1]
	want := githubItem{
		Owner:      "team",
		Repository: "billing-service",
		Number:     482,
		Title:      "Add idempotency keys",
		Link:       "https://github.com/billing-service/pull/Add idempotency keys",
		UpdatedAt:  at(13, 0),
	}
	if review.Owner != want.Owner || review.Repository != want.Repository || review.Number != want.Number ||
		review.Link != want.Link || !review.UpdatedAt.Equal(want.UpdatedAt) {
		t.Errorf("review request = %+v, want %+v", review, want)
	}
	if review.CIStatus != nil {
		t.Errorf("review request ciStatus = %q, want none: only my pull requests carry CI", *review.CIStatus)
	}
	if myPR := env.Data.PullRequests[0]; myPR.CIStatus == nil || *myPR.CIStatus != "none" {
		t.Errorf("my pull request ciStatus = %s, want none", deref(myPR.CIStatus))
	}
}

func TestAssignedIssuesCarryTheirProjectStatus(t *testing.T) {
	cases := []struct {
		name     string
		projects []github.ProjectItem
		want     []projectStatus
	}{
		{"in no project", nil, []projectStatus{}},
		{"in one project", []github.ProjectItem{{Project: "Sprint board", Status: "In Progress"}},
			[]projectStatus{{"Sprint board", "In Progress"}}},
		{"in several projects", []github.ProjectItem{
			{Project: "Sprint board", Status: "In Progress"},
			{Project: "Roadmap", Status: "Q1"},
		}, []projectStatus{{"Sprint board", "In Progress"}, {"Roadmap", "Q1"}}},
		{"in a project without a status", []github.ProjectItem{
			{Project: "Inbox", Status: ""},
			{Project: "Sprint board", Status: "Todo"},
		}, []projectStatus{{"Sprint board", "Todo"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeGitHub{lists: github.Lists{AssignedIssues: []github.AssignedIssue{
				assigned(issue("billing-service", 455, "Refund emails sent twice", at(10, 0)), c.projects...),
			}}}
			srv := startServerWith(t, serverDeps{github: []github.Owner{{Name: "team", Source: src}}})

			env := getGitHub(t, srv.URL)

			if len(env.Data.AssignedIssues) != 1 {
				t.Fatalf("assignedIssues = %+v, want one", env.Data.AssignedIssues)
			}
			got := env.Data.AssignedIssues[0].ProjectStatuses
			if got == nil {
				t.Fatalf("projectStatuses absent, want %v", c.want)
			}
			if !slices.Equal(*got, c.want) {
				t.Errorf("projectStatuses = %v, want %v", *got, c.want)
			}
		})
	}
}

func assertTitles(t *testing.T, list string, items []githubItem, want ...string) {
	t.Helper()
	got := itemTitles(items)
	if len(got) != len(want) {
		t.Fatalf("%s = %q, want %q", list, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %q, want %q", list, got, want)
		}
	}
}

func TestMyPullRequestsCarryTheCombinedCIStatusOfTheirChecks(t *testing.T) {
	run := func(status, conclusion string) github.WorkflowRun {
		return github.WorkflowRun{Status: status, Conclusion: conclusion}
	}
	cases := []struct {
		name     string
		statuses []string
		runs     []github.WorkflowRun
		want     string
	}{
		{"no checks", nil, nil, "none"},
		{"statuses all succeeded", []string{"success", "success"}, nil, "passing"},
		{"a status still pending", []string{"success", "pending"}, nil, "pending"},
		{"a status failed", []string{"success", "failure"}, nil, "failing"},
		{"a status errored", []string{"error"}, nil, "failing"},
		{"runs all succeeded", nil, []github.WorkflowRun{run("completed", "success"), run("completed", "success")}, "passing"},
		{"skipped and neutral runs don't fail", nil, []github.WorkflowRun{run("completed", "success"), run("completed", "skipped"), run("completed", "neutral")}, "passing"},
		{"a run still queued", nil, []github.WorkflowRun{run("completed", "success"), run("queued", "")}, "pending"},
		{"a run in progress", nil, []github.WorkflowRun{run("in_progress", "")}, "pending"},
		{"a run failed", nil, []github.WorkflowRun{run("completed", "failure")}, "failing"},
		{"a run timed out", nil, []github.WorkflowRun{run("completed", "timed_out")}, "failing"},
		{"a run was cancelled", nil, []github.WorkflowRun{run("completed", "cancelled")}, "failing"},
		{"a failure outweighs a pending check", []string{"pending"}, []github.WorkflowRun{run("completed", "failure")}, "failing"},
		{"statuses and runs together", []string{"success"}, []github.WorkflowRun{run("completed", "success")}, "passing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeGitHub{lists: github.Lists{MyPullRequests: []github.PullRequest{{
				Issue:        issue("personalspace", 3, "Server skeleton", at(14, 0)),
				Statuses:     c.statuses,
				WorkflowRuns: c.runs,
			}}}}
			srv := startServerWith(t, serverDeps{github: []github.Owner{{Name: "xeei", Source: src}}})

			env := getGitHub(t, srv.URL)

			if len(env.Data.PullRequests) != 1 {
				t.Fatalf("pullRequests = %+v, want one", env.Data.PullRequests)
			}
			if got := env.Data.PullRequests[0].CIStatus; got == nil || *got != c.want {
				t.Errorf("ciStatus = %s, want %q", deref(got), c.want)
			}
		})
	}
}

func TestGitHubWithBothListsEmptyIsEmpty(t *testing.T) {
	srv := startServerWith(t, serverDeps{github: []github.Owner{
		{Name: "xeei", Source: &fakeGitHub{}},
		{Name: "team", Source: &fakeGitHub{}},
	}})

	res, body := get(t, srv.URL+"/api/github")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var env githubEnvelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatal(err)
	}

	if env.State != "empty" {
		t.Errorf("state = %q, want empty", env.State)
	}
	if !strings.Contains(body, `"pullRequests":[]`) || !strings.Contains(body, `"assignedIssues":[]`) {
		t.Errorf("body = %s, want both lists empty", body)
	}
}

func TestOwnerWithoutATokenIsAProblemNamingThatOwner(t *testing.T) {
	personal := &fakeGitHub{lists: github.Lists{
		AssignedIssues: []github.AssignedIssue{assigned(issue("personalspace", 2, "Design the Dashboard", at(12, 0)))},
	}}
	team := &fakeGitHub{err: fmt.Errorf("keychain: %w", github.ErrNotSetUp)}
	srv := startServerWith(t, serverDeps{github: []github.Owner{
		{Name: "xeei", Source: personal},
		{Name: "team", Source: team},
	}})

	env := getGitHub(t, srv.URL)

	if env.State != "unavailable" {
		t.Errorf("state = %q, want unavailable", env.State)
	}
	if env.Problem == nil {
		t.Fatal("problem = nil, want one naming the owner without a token")
	}
	if env.Problem.Message != `No GitHub token for “team”` {
		t.Errorf("problem message = %q, want it to name team", env.Problem.Message)
	}
	if env.Problem.Command != "personalspace auth github --owner team" {
		t.Errorf("problem command = %q, want personalspace auth github --owner team", env.Problem.Command)
	}
}

func TestNoGitHubOwnersInTheConfigIsAProblem(t *testing.T) {
	srv := startServerWith(t, serverDeps{github: []github.Owner{}})

	env := getGitHub(t, srv.URL)

	if env.State != "unavailable" {
		t.Errorf("state = %q, want unavailable", env.State)
	}
	if env.Problem == nil || env.Problem.Message != "No GitHub owners in the config file" {
		t.Errorf("problem = %+v, want one saying no owners are configured", env.Problem)
	}
}

var errGitHubDown = errors.New("github: 502 bad gateway")

func TestGitHubGoesStaleThenRecoversThroughFreshness(t *testing.T) {
	personal := &fakeGitHub{lists: github.Lists{
		AssignedIssues: []github.AssignedIssue{assigned(issue("personalspace", 2, "Design the Dashboard", at(12, 0)))},
	}}
	team := &fakeGitHub{}
	clock := &fakeClock{now: at(14, 2)}
	srv := startServerWith(t, serverDeps{clock: clock, github: []github.Owner{
		{Name: "xeei", Source: personal},
		{Name: "team", Source: team},
	}})

	getGitHub(t, srv.URL)
	team.set(github.Lists{}, errGitHubDown)
	clock.Advance(10 * time.Minute) // 14:12
	env := getGitHub(t, srv.URL)

	if env.State != "stale" {
		t.Fatalf("state = %q, want stale: one owner failed after a success", env.State)
	}
	if !env.FetchedAt.Equal(at(14, 2)) || env.NextRetryAt == nil || !env.NextRetryAt.Equal(at(14, 13)) {
		t.Errorf("fetchedAt, nextRetryAt = %v, %v, want 14:02, 14:13", env.FetchedAt, env.NextRetryAt)
	}
	assertTitles(t, "assignedIssues", env.Data.AssignedIssues, "Design the Dashboard")

	clock.Advance(30 * time.Second)
	getGitHub(t, srv.URL)
	if team.callCount() != 2 {
		t.Errorf("team Source called %d times, want 2: failures are throttled to one a minute", team.callCount())
	}

	team.set(github.Lists{}, nil)
	clock.Advance(30 * time.Second) // 14:13
	env = getGitHub(t, srv.URL)
	if env.State != "loaded" || !env.FetchedAt.Equal(at(14, 13)) {
		t.Errorf("state, fetchedAt = %q, %v, want loaded at 14:13", env.State, env.FetchedAt)
	}
}

func TestGitHubFailingBeforeAnySuccessIsUnavailableWithRetryTime(t *testing.T) {
	srv := startServerWith(t, serverDeps{github: []github.Owner{
		{Name: "xeei", Source: &fakeGitHub{err: errGitHubDown}},
	}})

	env := getGitHub(t, srv.URL)

	if env.State != "unavailable" || env.Data != nil || env.Problem != nil {
		t.Errorf("envelope = %+v, want unavailable with no data and no problem", env)
	}
	if env.NextRetryAt == nil || !env.NextRetryAt.Equal(at(14, 13)) {
		t.Errorf("nextRetryAt = %v, want 14:13", env.NextRetryAt)
	}
}

func TestOneWidgetsFailingSourceDoesNotAffectTheOther(t *testing.T) {
	t.Run("GitHub down, Calendar fine", func(t *testing.T) {
		srv := startServerWith(t, serverDeps{
			calendar: &fakeCalendar{events: standup()},
			github:   []github.Owner{{Name: "xeei", Source: &fakeGitHub{err: errGitHubDown}}},
		})

		if env := getGitHub(t, srv.URL); env.State != "unavailable" {
			t.Errorf("github state = %q, want unavailable", env.State)
		}
		if env := getCalendar(t, srv.URL); env.State != "loaded" {
			t.Errorf("calendar state = %q, want loaded", env.State)
		}
	})
	t.Run("Calendar down, GitHub fine", func(t *testing.T) {
		srv := startServerWith(t, serverDeps{
			calendar: &fakeCalendar{err: errGoogleDown},
			github: []github.Owner{{Name: "xeei", Source: &fakeGitHub{lists: github.Lists{
				AssignedIssues: []github.AssignedIssue{assigned(issue("personalspace", 2, "Design the Dashboard", at(12, 0)))},
			}}}},
		})

		if env := getCalendar(t, srv.URL); env.State != "unavailable" {
			t.Errorf("calendar state = %q, want unavailable", env.State)
		}
		if env := getGitHub(t, srv.URL); env.State != "loaded" {
			t.Errorf("github state = %q, want loaded", env.State)
		}
	})
}

func TestAMissingTokenIsReportedEvenWhenAnotherOwnerFails(t *testing.T) {
	srv := startServerWith(t, serverDeps{github: []github.Owner{
		{Name: "xeei", Source: &fakeGitHub{err: errGitHubDown}},
		{Name: "team", Source: &fakeGitHub{err: github.ErrNotSetUp}},
	}})

	env := getGitHub(t, srv.URL)

	if env.Problem == nil || env.Problem.Command != "personalspace auth github --owner team" {
		t.Errorf("problem = %+v, want the command for team", env.Problem)
	}
}

func TestARefusedTokenIsAProblemSayingSo(t *testing.T) {
	srv := startServerWith(t, serverDeps{github: []github.Owner{
		{Name: "team", Source: &fakeGitHub{err: fmt.Errorf("401: %w", github.ErrTokenRefused)}},
	}})

	env := getGitHub(t, srv.URL)

	if env.Problem == nil {
		t.Fatal("problem = nil, want one saying the token was refused")
	}
	if env.Problem.Message != `GitHub refused the token for “team”` {
		t.Errorf("problem message = %q, want it to say the token for team was refused", env.Problem.Message)
	}
	if env.Problem.Command != "personalspace auth github --owner team" {
		t.Errorf("problem command = %q, want personalspace auth github --owner team", env.Problem.Command)
	}
}

func deref(s *string) string {
	if s == nil {
		return "<absent>"
	}
	return *s
}
