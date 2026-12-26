package server_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Xeei/PersonalSpace/internal/github"
)

type contributionDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
	Level int    `json:"level"`
}

// getContributions reads the GitHub endpoint's contributions and its state.
func getContributions(t *testing.T, url string) (string, *[]contributionDay) {
	t.Helper()
	_, body := get(t, url+"/api/github")
	var env struct {
		State string `json:"state"`
		Data  *struct {
			Contributions *[]contributionDay `json:"contributions"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	if env.Data == nil {
		t.Fatalf("body = %s, want data", body)
	}
	return env.State, env.Data.Contributions
}

func TestContributionsHoldOneDayForEachDayOfThePastYearEndingToday(t *testing.T) {
	personal := &fakeGitHub{lists: github.Lists{
		ReviewRequests: []github.Issue{issue("personalspace", 3, "Server skeleton", at(9, 0))},
		Contributions: []github.ContributionCount{
			// GitHub's calendar starts on the Sunday before a year ago: older days are dropped.
			{Date: "2025-12-21", Count: 9},
			{Date: "2025-12-22", Count: 1},
			{Date: "2026-06-01", Count: 3},
			{Date: "2026-12-21", Count: 2},
			// Days GitHub leaves out count 0.
		},
	}}
	srv := startServerWith(t, serverDeps{github: []github.Owner{{Name: "xeei", Source: personal}}})

	_, got := getContributions(t, srv.URL)

	if got == nil {
		t.Fatal("contributions absent")
	}
	days := *got
	// 2025-12-22 to 2026-12-21, today in the Mac's time zone (the fake clock's: Bangkok).
	if len(days) != 365 {
		t.Fatalf("got %d days, want 365", len(days))
	}
	if first, last := days[0], days[len(days)-1]; first.Date != "2025-12-22" || last.Date != "2026-12-21" {
		t.Errorf("days run %s to %s, want 2025-12-22 to 2026-12-21", first.Date, last.Date)
	}
	counts := map[string]int{}
	total := 0
	for _, d := range days {
		counts[d.Date] = d.Count
		total += d.Count
	}
	if counts["2025-12-22"] != 1 || counts["2026-06-01"] != 3 || counts["2026-12-21"] != 2 || counts["2026-03-15"] != 0 {
		t.Errorf("counts = %v, want GitHub's counts and 0 for missing days", counts)
	}
	if total != 6 {
		t.Errorf("total = %d, want 6: the day before the year starts doesn't count", total)
	}
}

func TestContributionLevelsShadeEachDayByTheQuartilesOfActiveDays(t *testing.T) {
	personal := &fakeGitHub{lists: github.Lists{Contributions: []github.ContributionCount{
		{Date: "2026-12-14", Count: 1},
		{Date: "2026-12-15", Count: 2},
		{Date: "2026-12-16", Count: 3},
		{Date: "2026-12-17", Count: 5},
		{Date: "2026-12-18", Count: 6},
		{Date: "2026-12-19", Count: 8},
	}}}
	srv := startServerWith(t, serverDeps{github: []github.Owner{{Name: "xeei", Source: personal}}})

	_, got := getContributions(t, srv.URL)

	levels := map[string]int{}
	for _, d := range *got {
		levels[d.Date] = d.Level
	}
	// Active days sorted: 1 2 3 5 6 8; quartile counts 2, 5 and 6.
	want := map[string]int{
		"2026-12-13": 0, // none
		"2026-12-14": 1, // quietest quarter
		"2026-12-15": 1,
		"2026-12-16": 2,
		"2026-12-17": 2,
		"2026-12-18": 3,
		"2026-12-19": 4, // busiest quarter
	}
	for date, level := range want {
		if levels[date] != level {
			t.Errorf("level on %s = %d, want %d", date, levels[date], level)
		}
	}
}

func TestOneVeryBusyDayDoesNotFlattenTheOtherLevels(t *testing.T) {
	counts := []github.ContributionCount{{Date: "2026-12-01", Count: 500}}
	for i, c := range []int{1, 2, 3, 4, 5, 6, 7} {
		counts = append(counts, github.ContributionCount{Date: fmt.Sprintf("2026-12-%02d", 10+i), Count: c})
	}
	srv := startServerWith(t, serverDeps{github: []github.Owner{{Name: "xeei", Source: &fakeGitHub{lists: github.Lists{Contributions: counts}}}}})

	_, got := getContributions(t, srv.URL)

	// Against the busiest day alone, 1 to 7 would all be level 1.
	seen := map[int]bool{}
	for _, d := range *got {
		switch {
		case d.Count == 500 && d.Level != 4:
			t.Errorf("the busiest day is level %d, want 4", d.Level)
		case d.Count > 0 && d.Count < 500:
			seen[d.Level] = true
		}
	}
	for _, level := range []int{1, 2, 3} {
		if !seen[level] {
			t.Errorf("no ordinary day at level %d, want the days with 1 to 7 spread over levels 1 to 3", level)
		}
	}
}

func TestContributionsComeFromTheOwnerThatIsAUserAccount(t *testing.T) {
	// An organization's Source has no contribution calendar.
	team := &fakeGitHub{lists: github.Lists{}}
	personal := &fakeGitHub{lists: github.Lists{Contributions: []github.ContributionCount{{Date: "2026-12-21", Count: 4}}}}
	srv := startServerWith(t, serverDeps{github: []github.Owner{
		{Name: "team", Source: team},
		{Name: "xeei", Source: personal},
	}})

	_, got := getContributions(t, srv.URL)

	days := *got
	if last := days[len(days)-1]; last.Count != 4 {
		t.Errorf("today = %+v, want xeei's 4 contributions", last)
	}
}

func TestContributionsStillShowWhenTheListsAreEmpty(t *testing.T) {
	personal := &fakeGitHub{lists: github.Lists{Contributions: []github.ContributionCount{{Date: "2026-12-20", Count: 7}}}}
	srv := startServerWith(t, serverDeps{github: []github.Owner{{Name: "xeei", Source: personal}}})

	state, got := getContributions(t, srv.URL)

	if state != "empty" {
		t.Errorf("state = %q, want empty: nothing needs me", state)
	}
	if got == nil || len(*got) != 365 {
		t.Fatalf("contributions = %v, want 365 days", got)
	}
}

func TestContributionsAreEmptyWithoutAUserAccount(t *testing.T) {
	team := &fakeGitHub{lists: github.Lists{ReviewRequests: []github.Issue{issue("web-app", 1, "Fix", at(9, 0))}}}
	srv := startServerWith(t, serverDeps{github: []github.Owner{{Name: "team", Source: team}}})

	_, got := getContributions(t, srv.URL)

	if got == nil || len(*got) != 0 {
		t.Errorf("contributions = %v, want an empty list", got)
	}
}
