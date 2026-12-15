package ucase

import (
	"context"
	"slices"
	"testing"
	"time"

	"tast/internal/domain"
)

func TestVaultPaths(t *testing.T) {
	cases := []struct {
		in, title string
		ok        bool
	}{
		{"Note.md", "Note", true},
		{"Thesis/Ch 1.md", "Ch 1", true},
		{"Thesis/sub/deep.md", "deep", true},
		{"Inbox/idea.MD", "idea", true},
		{".obsidian/app.md", "", false},
		{"Thesis/.trash/old.md", "", false},
		{"image.png", "", false},
		{"../../etc/x.md", "x", true}, // cleaned, never escapes
	}
	for _, c := range cases {
		ti, ok := splitVaultPath(c.in)
		if ti != c.title || ok != c.ok {
			t.Errorf("splitVaultPath(%q) = %q, %v", c.in, ti, ok)
		}
	}
	if r := commonRoot([]string{"V/a.md", "V/P/b.md"}); r != "V/" {
		t.Errorf("commonRoot = %q", r)
	}
	if r := commonRoot([]string{"V/a.md", "b.md"}); r != "" {
		t.Errorf("commonRoot mixed = %q", r)
	}

	used := map[string]bool{}
	a := uniqueName(used, "P/", vaultName("a/b: c?"), ".md")
	b := uniqueName(used, "P/", vaultName("A-b- c-"), ".md")
	if a != "a-b- c-.md" || b != "A-b- c- (2).md" {
		t.Errorf("uniqueName = %q, %q", a, b)
	}
	if vaultName(" .. ") != "Untitled" {
		t.Error("blank name")
	}
}

func TestFillProgress(t *testing.T) {
	today, _ := domain.ParseDate("2027-01-10")
	deadline, _ := domain.ParseDate("2027-01-13")
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	last := now.Add(-8 * 24 * time.Hour)

	c := domain.DashboardCard{TotalTasks: 3, DoneTasks: 1, LastActivityAt: &last}
	c.Deadline = &deadline
	fillProgress(&c, today, now)
	if c.Percent != 33 || *c.DaysLeft != 3 || *c.DaysSinceActivity != 8 || !c.Stalled || c.Members == nil {
		t.Fatalf("%+v", c)
	}

	empty := domain.DashboardCard{}
	fillProgress(&empty, today, now)
	if empty.Percent != 0 || empty.Stalled || empty.DaysLeft != nil {
		t.Fatalf("%+v", empty)
	}
}

// fakeStatuses serves one fixed workflow; only List is used by pickStatus.
type fakeStatuses struct{ StatusStore }

func (fakeStatuses) List(context.Context, string) ([]domain.Status, error) {
	return []domain.Status{{ID: "todo"}, {ID: "doing"}, {ID: "review"}, {ID: "done", IsDone: true}}, nil
}

func TestPickStatus(t *testing.T) {
	u := &TaskUcase{statuses: fakeStatuses{}}
	yes, no := true, false
	cases := []struct {
		want string
		done *bool
		out  string
	}{
		{"", nil, "todo"},         // new task: first column
		{"review", nil, "review"}, // kept
		{"other", nil, "todo"},    // another project's status (task moved): first column
		{"doing", &yes, "done"},   // checkbox ticked
		{"done", &yes, "done"},    // already done stays
		{"done", &no, "todo"},     // unticked: first open status
		{"review", &no, "review"}, // already open stays where it is
	}
	for _, c := range cases {
		got, err := u.pickStatus(context.Background(), "p", c.want, c.done)
		if err != nil || got.ID != c.out {
			t.Errorf("pickStatus(%q, %v) = %q, %v; want %q", c.want, c.done, got.ID, err, c.out)
		}
	}
}

func TestLinkHelpers(t *testing.T) {
	if got := dedupe([]string{"a", "", "b", "a"}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("dedupe = %v", got)
	}
	if got := added([]string{"a"}, []string{"a", "b"}); !slices.Equal(got, []string{"b"}) {
		t.Errorf("added = %v", got)
	}
	if !sameSet([]string{"a", "b"}, []string{"b", "a"}) || sameSet([]string{"a"}, []string{"a", "b"}) {
		t.Error("sameSet")
	}
	d := func(s string) *domain.Date { v, _ := domain.ParseDate(s); return &v }
	if checkDates(d("2026-12-10"), d("2026-12-09")) == nil {
		t.Error("start after deadline must be refused")
	}
	if checkDates(d("2026-12-09"), d("2026-12-09")) != nil || checkDates(nil, d("2026-12-09")) != nil {
		t.Error("same day or no start must be fine")
	}
}

func TestDaysToFit(t *testing.T) {
	d := func(s string) domain.Date { v, _ := domain.ParseDate(s); return v }
	for _, c := range []struct {
		start, latest string
		want          int
	}{
		{"2026-12-20", "2026-12-18", 0}, // already after
		{"2026-12-18", "2026-12-18", 1}, // same day: next day
		{"2026-12-10", "2026-12-18", 9},
	} {
		if got := daysToFit(d(c.start), d(c.latest)); got != c.want {
			t.Errorf("daysToFit(%s, %s) = %d, want %d", c.start, c.latest, got, c.want)
		}
	}
}
