package ucase

import (
	"context"
	"fmt"
	"regexp"

	"tast/internal/consts"
	"tast/internal/domain"
)

type ProjectUcase struct {
	tx       TxRunner
	projects ProjectStore
	members  MemberStore
	tasks    TaskStore
	statuses StatusStore
	activity ActivityStore
	notes    NotificationStore
	files    FileStore
	cleaner  FileCleaner
}

// FileCleaner removes stored bytes once their rows are gone (FileUcase).
type FileCleaner interface {
	RemoveObjects(ctx context.Context, files []domain.File)
}

func NewProjectUcase(tx TxRunner, projects ProjectStore, members MemberStore, tasks TaskStore, statuses StatusStore,
	activity ActivityStore, notifications NotificationStore, files FileStore, cleaner FileCleaner) *ProjectUcase {
	return &ProjectUcase{tx: tx, projects: projects, members: members, tasks: tasks, statuses: statuses,
		activity: activity, notes: notifications, files: files, cleaner: cleaner}
}

var statusColor = regexp.MustCompile(consts.StatusColorPattern)

func (u *ProjectUcase) List(ctx context.Context, userID string) ([]domain.Project, error) {
	return u.projects.ListForUser(ctx, userID)
}

func (u *ProjectUcase) Create(ctx context.Context, userID string, in domain.NewProject) (domain.Project, error) {
	var err error
	if in.Name, err = cleanText(in.Name, consts.FieldName, consts.ProjectNameMaxLen); err != nil {
		return domain.Project{}, err
	}
	if in.Description, err = cleanOptional(in.Description, consts.FieldDesc, consts.DescMaxLen); err != nil {
		return domain.Project{}, err
	}
	if in.ParentID != nil {
		// Sub-projects go one level deep, and only members of the parent can add one.
		if _, err := requireRole(ctx, u.members, *in.ParentID, userID); err != nil {
			return domain.Project{}, err
		}
		parent, err := u.projects.Get(ctx, *in.ParentID)
		if err != nil {
			return domain.Project{}, err
		}
		if parent.ParentID != nil {
			return domain.Project{}, fmt.Errorf("%w: a sub-project can't have sub-projects", consts.ErrInvalidInput)
		}
	}
	var p domain.Project
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		p, err = createProject(ctx, u.projects, u.members, u.statuses, u.activity, userID, in)
		return err
	})
	return p, err
}

func (u *ProjectUcase) Get(ctx context.Context, userID, id string) (domain.ProjectDetail, error) {
	role, err := requireRole(ctx, u.members, id, userID)
	if err != nil {
		return domain.ProjectDetail{}, err
	}
	p, err := u.projects.Get(ctx, id)
	return domain.ProjectDetail{Project: p, Role: role}, err
}

func (u *ProjectUcase) Update(ctx context.Context, userID, id string, patch domain.ProjectPatch) (domain.Project, error) {
	if _, err := requireRole(ctx, u.members, id, userID); err != nil {
		return domain.Project{}, err
	}
	p, err := u.projects.Get(ctx, id)
	if err != nil {
		return p, err
	}

	var changes []string
	if patch.Name != nil {
		name, err := cleanText(*patch.Name, consts.FieldName, consts.ProjectNameMaxLen)
		if err != nil {
			return p, err
		}
		if name != p.Name {
			p.Name, changes = name, append(changes, consts.FieldName)
		}
	}
	if patch.Status != nil && *patch.Status != p.Status {
		if err := oneOf(*patch.Status, consts.FieldStatus,
			consts.ProjectStatusActive, consts.ProjectStatusPaused, consts.ProjectStatusDone); err != nil {
			return p, err
		}
		p.Status, changes = *patch.Status, append(changes, consts.FieldStatus)
	}
	if patch.Description.Set {
		desc, err := cleanOptional(patch.Description.Value, consts.FieldDesc, consts.DescMaxLen)
		if err != nil {
			return p, err
		}
		if !eqPtr(desc, p.Description) {
			p.Description, changes = desc, append(changes, consts.FieldDesc)
		}
	}
	if patch.Deadline.Set && !eqPtr(patch.Deadline.Value, p.Deadline) {
		p.Deadline, changes = patch.Deadline.Value, append(changes, consts.FieldDeadline)
	}
	if len(changes) == 0 {
		return p, nil
	}

	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if p, err = u.projects.Update(ctx, p); err != nil {
			return err
		}
		return u.activity.Add(ctx, p.ID, userID, consts.ActivityProjectUpdated, map[string]any{consts.DetailChanges: changes})
	})
	return p, err
}

func (u *ProjectUcase) Delete(ctx context.Context, userID, id string) error {
	if err := requireOwner(ctx, u.members, id, userID); err != nil {
		return err
	}
	files, err := u.files.ListByProject(ctx, id) // its sub-projects' files go with it too
	if err != nil {
		return err
	}
	if err := u.projects.Delete(ctx, id); err != nil {
		return err
	}
	u.cleaner.RemoveObjects(ctx, files)
	return nil
}

func (u *ProjectUcase) Members(ctx context.Context, userID, id string) ([]domain.Member, error) {
	if _, err := requireRole(ctx, u.members, id, userID); err != nil {
		return nil, err
	}
	return u.members.List(ctx, id)
}

// RemoveMember lets the owner remove anyone else, and any member leave. The owner can't leave.
func (u *ProjectUcase) RemoveMember(ctx context.Context, userID, id, targetID string) error {
	id, err := u.rootID(ctx, id)
	if err != nil {
		return err
	}
	action := consts.ActivityMemberRemoved
	if targetID == userID {
		role, err := requireRole(ctx, u.members, id, userID)
		if err != nil {
			return err
		}
		if role == consts.RoleOwner {
			return fmt.Errorf("%w: the owner can't leave; delete the project instead", consts.ErrInvalidInput)
		}
		action = consts.ActivityMemberLeft
	} else if err := requireOwner(ctx, u.members, id, userID); err != nil {
		return err
	}

	return u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := u.members.Remove(ctx, id, targetID); err != nil {
			return err
		}
		if err := u.tasks.UnassignInProject(ctx, id, targetID); err != nil {
			return err
		}
		if err := u.activity.Add(ctx, id, userID, action, map[string]any{consts.DetailUserID: targetID}); err != nil {
			return err
		}
		return notify(ctx, u.notes, domain.NewNotification{UserID: targetID, Kind: consts.NotifyRemoved, ActorID: userID, ProjectID: id})
	})
}

func (u *ProjectUcase) Invite(ctx context.Context, userID, id string) (domain.Invite, error) {
	id, err := u.rootID(ctx, id)
	if err != nil {
		return domain.Invite{}, err
	}
	if err := requireOwner(ctx, u.members, id, userID); err != nil {
		return domain.Invite{}, err
	}
	token, err := u.projects.InviteToken(ctx, id)
	return domain.Invite{Token: token}, err
}

// ResetInvite makes the old link stop working.
func (u *ProjectUcase) ResetInvite(ctx context.Context, userID, id string) (domain.Invite, error) {
	id, err := u.rootID(ctx, id)
	if err != nil {
		return domain.Invite{}, err
	}
	if err := requireOwner(ctx, u.members, id, userID); err != nil {
		return domain.Invite{}, err
	}
	var token string
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if token, err = u.projects.ResetInviteToken(ctx, id); err != nil {
			return err
		}
		return u.activity.Add(ctx, id, userID, consts.ActivityInviteReset, nil)
	})
	return domain.Invite{Token: token}, err
}

// InviteInfo tells someone holding the link which project it is and who owns it, before they join.
func (u *ProjectUcase) InviteInfo(ctx context.Context, token string) (domain.InviteInfo, error) {
	return u.projects.InviteInfo(ctx, token)
}

// Join adds the user as a member of the project behind the invite token. Joining twice is a no-op.
func (u *ProjectUcase) Join(ctx context.Context, userID, token string) (domain.Project, error) {
	p, err := u.projects.GetByInviteToken(ctx, token)
	if err != nil {
		return p, err
	}
	if p.ParentID != nil {
		return domain.Project{}, consts.ErrNotFound // invites are for top-level projects only
	}
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		added, err := u.members.Add(ctx, p.ID, userID, consts.RoleMember)
		if err != nil || !added {
			return err
		}
		if err := u.activity.Add(ctx, p.ID, userID, consts.ActivityMemberJoined, map[string]any{consts.DetailUserID: userID}); err != nil {
			return err
		}
		members, err := u.members.List(ctx, p.ID)
		if err != nil {
			return err
		}
		for _, m := range members {
			if m.Role == consts.RoleOwner {
				if err := notify(ctx, u.notes, domain.NewNotification{UserID: m.UserID, Kind: consts.NotifyMemberJoined, ActorID: userID, ProjectID: p.ID}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return p, err
}

// Activity returns one page of the project's feed, newest first, and the total count.
func (u *ProjectUcase) Activity(ctx context.Context, userID, id string, page, limit int) ([]domain.Activity, int64, error) {
	if _, err := requireRole(ctx, u.members, id, userID); err != nil {
		return nil, 0, err
	}
	return u.activity.List(ctx, id, limit, (page-1)*limit)
}

// Statuses returns the workflow of the project's top-level project, in board order.
func (u *ProjectUcase) Statuses(ctx context.Context, userID, id string) ([]domain.Status, error) {
	if _, err := requireRole(ctx, u.members, id, userID); err != nil {
		return nil, err
	}
	return u.statuses.List(ctx, id)
}

// SaveStatuses replaces the workflow with rows in order (the board's column order): rows with an ID are
// renamed and moved, rows without one are added, and missing ones are deleted unless tasks still use them.
// At least one status must count as done and one must not, so the task checkbox always has somewhere to go.
func (u *ProjectUcase) SaveStatuses(ctx context.Context, userID, id string, rows []domain.StatusInput) ([]domain.Status, error) {
	if _, err := requireRole(ctx, u.members, id, userID); err != nil {
		return nil, err
	}
	p, err := u.projects.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || len(rows) > consts.MaxStatuses {
		return nil, fmt.Errorf("%w: %s must have 1-%d rows", consts.ErrInvalidInput, consts.FieldStatuses, consts.MaxStatuses)
	}
	var hasDone, hasOpen bool
	for i := range rows {
		if rows[i].Name, err = cleanText(rows[i].Name, consts.FieldName, consts.StatusNameMaxLen); err != nil {
			return nil, err
		}
		if !statusColor.MatchString(rows[i].Color) {
			return nil, fmt.Errorf("%w: %s must look like #4f46e5", consts.ErrInvalidInput, consts.FieldColor)
		}
		hasDone, hasOpen = hasDone || rows[i].IsDone, hasOpen || !rows[i].IsDone
	}
	if !hasDone || !hasOpen {
		return nil, fmt.Errorf("%w: keep at least one status that counts as done and one that doesn't", consts.ErrInvalidInput)
	}
	current, err := u.statuses.List(ctx, id)
	if err != nil {
		return nil, err
	}
	kept := map[string]bool{}
	for _, r := range rows {
		kept[r.ID] = r.ID != ""
	}
	root := p.RootID()
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		for _, s := range current {
			if kept[s.ID] {
				continue
			}
			n, err := u.statuses.TaskCount(ctx, s.ID)
			if err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("%w: move the %d tasks in %q before deleting it", consts.ErrInvalidInput, n, s.Name)
			}
			if err := u.statuses.Delete(ctx, s.ID); err != nil {
				return err
			}
		}
		owned := map[string]bool{}
		for _, s := range current {
			owned[s.ID] = true
		}
		for i, r := range rows {
			s := domain.Status{ID: r.ID, ProjectID: root, Name: r.Name, Color: r.Color, Position: i, IsDone: r.IsDone}
			if r.ID == "" {
				if _, err := u.statuses.Create(ctx, s); err != nil {
					return err
				}
				continue
			}
			if !owned[r.ID] {
				return consts.ErrNotFound // a status from another project
			}
			if err := u.statuses.Update(ctx, s); err != nil {
				return err
			}
		}
		return u.activity.Add(ctx, root, userID, consts.ActivityStatusesSaved, nil)
	})
	if err != nil {
		return nil, err
	}
	return u.statuses.List(ctx, id)
}

// rootID maps a sub-project to its top-level project, where memberships and invites live.
func (u *ProjectUcase) rootID(ctx context.Context, id string) (string, error) {
	p, err := u.projects.Get(ctx, id)
	return p.RootID(), err
}
