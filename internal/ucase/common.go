package ucase

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"tast/internal/consts"
	"tast/internal/domain"
)

// requireRole returns the user's role in the project. Non-members get ErrNotFound,
// so a project's existence isn't revealed to people outside it.
func requireRole(ctx context.Context, members MemberStore, projectID, userID string) (string, error) {
	return members.Role(ctx, projectID, userID)
}

func requireOwner(ctx context.Context, members MemberStore, projectID, userID string) error {
	role, err := requireRole(ctx, members, projectID, userID)
	if err != nil {
		return err
	}
	if role != consts.RoleOwner {
		return consts.ErrForbidden
	}
	return nil
}

// record writes one activity line for a change in a project.
func record(ctx context.Context, activity ActivityStore, projectID *string, actorID, action string, detail map[string]any) error {
	if projectID == nil {
		return nil
	}
	return activity.Add(ctx, *projectID, actorID, action, detail)
}

func cleanText(s, field string, maxLen int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxLen {
		return "", fmt.Errorf("%w: %s must be 1-%d characters", consts.ErrInvalidInput, field, maxLen)
	}
	return s, nil
}

// cleanOptional trims an optional text field; blank becomes nil.
func cleanOptional(s *string, field string, maxLen int) (*string, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	v, err := cleanText(*s, field, maxLen)
	return &v, err
}

func oneOf(v, field string, allowed ...string) error {
	if !slices.Contains(allowed, v) {
		return fmt.Errorf("%w: %s must be one of %s", consts.ErrInvalidInput, field, strings.Join(allowed, ", "))
	}
	return nil
}

func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// createProject must run inside a transaction: a top-level project gets its owner membership and the
// default statuses (a sub-project shares its parent's), plus one activity line either way.
func createProject(ctx context.Context, projects ProjectStore, members MemberStore, statuses StatusStore,
	activity ActivityStore, userID string, in domain.NewProject) (domain.Project, error) {
	p, err := projects.Create(ctx, in)
	if err != nil {
		return p, err
	}
	action := consts.ActivitySubCreated
	if p.ParentID == nil {
		action = consts.ActivityProjectCreated
		if _, err := members.Add(ctx, p.ID, userID, consts.RoleOwner); err != nil {
			return p, err
		}
		for i, d := range consts.DefaultStatuses {
			if _, err := statuses.Create(ctx, domain.Status{ProjectID: p.ID, Name: d.Name, Color: d.Color, Position: i, IsDone: d.IsDone}); err != nil {
				return p, err
			}
		}
	}
	return p, activity.Add(ctx, p.ID, userID, action, map[string]any{consts.DetailTitle: p.Name})
}

// notify delivers a notification unless it would go to the person who made the change.
func notify(ctx context.Context, store NotificationStore, n domain.NewNotification) error {
	if n.UserID == "" || n.UserID == n.ActorID {
		return nil
	}
	return store.Add(ctx, n)
}

// requireProject rejects input with no project: every task and note sits in one.
func requireProject(id *string) error {
	if id == nil || *id == "" {
		return fmt.Errorf("%w: %s is required", consts.ErrInvalidInput, consts.FieldProject)
	}
	return nil
}

func truncateRunes(s string, maxLen int) string {
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	return string([]rune(s)[:maxLen])
}
