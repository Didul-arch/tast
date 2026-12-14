package ucase

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"tast/internal/consts"
	"tast/internal/domain"
)

// ViewUcase serves the read-mostly screens: Dashboard, Today, Inbox (notifications) and Search.
type ViewUcase struct {
	views         ViewStore
	members       MemberStore
	activity      ActivityStore
	notifications NotificationStore
}

func NewViewUcase(views ViewStore, members MemberStore, activity ActivityStore, notifications NotificationStore) *ViewUcase {
	return &ViewUcase{views: views, members: members, activity: activity, notifications: notifications}
}

// RecentActivity is the newest activity across all the user's projects, for the dashboard.
func (u *ViewUcase) RecentActivity(ctx context.Context, userID string) ([]domain.Activity, error) {
	return u.activity.Recent(ctx, userID, consts.RecentActivityMax)
}

// Dashboard returns every active project the user is in, with progress worked out.
// today is the caller's calendar day; now is used for days since last activity.
func (u *ViewUcase) Dashboard(ctx context.Context, userID string, today domain.Date, now time.Time) ([]domain.DashboardCard, error) {
	cards, err := u.views.Dashboard(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}
	members, err := u.members.ListForProjects(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range cards {
		cards[i].Members = members[cards[i].ID]
		fillProgress(&cards[i], today, now)
	}
	return cards, nil
}

// fillProgress computes the calculated fields: % done, days left, days idle, stalled.
func fillProgress(c *domain.DashboardCard, today domain.Date, now time.Time) {
	if c.TotalTasks > 0 {
		c.Percent = c.DoneTasks * consts.PercentScale / c.TotalTasks
	}
	if c.Deadline != nil {
		left := today.DaysUntil(*c.Deadline)
		c.DaysLeft = &left
	}
	if c.LastActivityAt != nil {
		idle := int(now.Sub(*c.LastActivityAt).Hours() / consts.HoursInDay)
		c.DaysSinceActivity = &idle
		c.Stalled = idle >= consts.StalledAfterDays
	}
	if c.Members == nil {
		c.Members = []domain.Member{}
	}
}

func (u *ViewUcase) Today(ctx context.Context, userID string, today domain.Date) ([]domain.Task, error) {
	return u.views.Today(ctx, userID, today)
}

// Notifications is the user's Inbox: what changed for them, unread first.
func (u *ViewUcase) Notifications(ctx context.Context, userID string) ([]domain.Notification, error) {
	return u.notifications.List(ctx, userID, consts.NotificationsMax)
}

func (u *ViewUcase) UnreadCount(ctx context.Context, userID string) (int, error) {
	return u.notifications.Unread(ctx, userID)
}

// MarkRead marks the given notifications read, or all of them when ids is empty.
func (u *ViewUcase) MarkRead(ctx context.Context, userID string, ids []int64) error {
	return u.notifications.MarkRead(ctx, userID, ids)
}

func (u *ViewUcase) Search(ctx context.Context, userID, q string) (domain.SearchResult, error) {
	q = strings.TrimSpace(q)
	if q == "" || utf8.RuneCountInString(q) > consts.SearchQueryMaxLen {
		return domain.SearchResult{}, fmt.Errorf("%w: %s must be 1-%d characters", consts.ErrInvalidInput, consts.FieldQuery, consts.SearchQueryMaxLen)
	}
	tasks, err := u.views.SearchTasks(ctx, userID, q, consts.SearchLimit)
	if err != nil {
		return domain.SearchResult{}, err
	}
	notes, err := u.views.SearchNotes(ctx, userID, q, consts.SearchLimit)
	return domain.SearchResult{Tasks: tasks, Notes: notes}, err
}
