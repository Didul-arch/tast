package ucase

import (
	"context"
	"errors"
	"fmt"

	"tast/internal/consts"
	"tast/internal/domain"
)

type TaskUcase struct {
	tx       TxRunner
	tasks    TaskStore
	members  MemberStore
	statuses StatusStore
	activity ActivityStore
	notes    NotificationStore
}

func NewTaskUcase(tx TxRunner, tasks TaskStore, members MemberStore, statuses StatusStore,
	activity ActivityStore, notifications NotificationStore) *TaskUcase {
	return &TaskUcase{tx: tx, tasks: tasks, members: members, statuses: statuses,
		activity: activity, notes: notifications}
}

// ListByProject returns the project's tasks, its sub-projects' included.
func (u *TaskUcase) ListByProject(ctx context.Context, userID, projectID string) ([]domain.Task, error) {
	if _, err := requireRole(ctx, u.members, projectID, userID); err != nil {
		return nil, err
	}
	return u.tasks.ListByProject(ctx, projectID)
}

func (u *TaskUcase) Create(ctx context.Context, userID string, in domain.NewTask) (domain.Task, error) {
	title, err := cleanText(in.Title, consts.FieldTitle, consts.TaskTitleMaxLen)
	if err != nil {
		return domain.Task{}, err
	}
	desc, err := cleanOptional(in.Description, consts.FieldDesc, consts.DescMaxLen)
	if err != nil {
		return domain.Task{}, err
	}
	if err := requireProject(in.ProjectID); err != nil {
		return domain.Task{}, err
	}
	if _, err := requireRole(ctx, u.members, *in.ProjectID, userID); err != nil {
		return domain.Task{}, err
	}
	status, err := u.pickStatus(ctx, *in.ProjectID, in.StatusID, nil)
	if err != nil {
		return domain.Task{}, err
	}
	t := domain.Task{
		ProjectID: in.ProjectID, CreatedBy: userID, Title: title, Description: desc,
		StatusID: status.ID, DueDate: in.DueDate, IsToday: in.IsToday,
	}
	if in.AssigneeID != nil {
		if err := u.checkAssignee(ctx, *in.ProjectID, *in.AssigneeID); err != nil {
			return domain.Task{}, err
		}
		t.AssigneeID, t.AssignerID = in.AssigneeID, &userID
	}

	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if t, err = u.tasks.Create(ctx, t); err != nil {
			return err
		}
		if err := record(ctx, u.activity, t.ProjectID, userID, consts.ActivityTaskCreated, taskDetail(t, status.Name, nil)); err != nil {
			return err
		}
		return u.notifyAssigned(ctx, t, userID)
	})
	return t, err
}

func (u *TaskUcase) Get(ctx context.Context, userID, id string) (domain.Task, error) {
	t, err := u.tasks.Get(ctx, id)
	if err != nil {
		return t, err
	}
	_, err = requireRole(ctx, u.members, *t.ProjectID, userID)
	return t, err
}

func (u *TaskUcase) Update(ctx context.Context, userID, id string, patch domain.TaskPatch) (domain.Task, error) {
	t, err := u.Get(ctx, userID, id)
	if err != nil {
		return t, err
	}
	old := t
	var changes []string

	if patch.Title != nil {
		title, err := cleanText(*patch.Title, consts.FieldTitle, consts.TaskTitleMaxLen)
		if err != nil {
			return old, err
		}
		if title != t.Title {
			t.Title, changes = title, append(changes, consts.FieldTitle)
		}
	}
	if patch.Description.Set {
		desc, err := cleanOptional(patch.Description.Value, consts.FieldDesc, consts.DescMaxLen)
		if err != nil {
			return old, err
		}
		if !eqPtr(desc, t.Description) {
			t.Description, changes = desc, append(changes, consts.FieldDesc)
		}
	}
	if patch.ProjectID.Set && !eqPtr(patch.ProjectID.Value, t.ProjectID) {
		if err := requireProject(patch.ProjectID.Value); err != nil {
			return old, err
		}
		if _, err := requireRole(ctx, u.members, *patch.ProjectID.Value, userID); err != nil {
			return old, err
		}
		t.ProjectID, changes = patch.ProjectID.Value, append(changes, consts.FieldProject)
	}
	// The status is re-checked whenever it or the project changes: statuses belong to the top-level project.
	wantStatus := t.StatusID
	if patch.StatusID != nil {
		wantStatus = *patch.StatusID
	}
	status, err := u.pickStatus(ctx, *t.ProjectID, wantStatus, patch.Done)
	if err != nil {
		return old, err
	}
	if status.ID != t.StatusID {
		t.StatusID, changes = status.ID, append(changes, consts.FieldStatus)
	}
	if patch.DueDate.Set && !eqPtr(patch.DueDate.Value, t.DueDate) {
		t.DueDate, changes = patch.DueDate.Value, append(changes, consts.FieldDueDate)
	}
	if patch.IsToday != nil && *patch.IsToday != t.IsToday {
		t.IsToday, changes = *patch.IsToday, append(changes, consts.FieldIsToday)
	}
	if patch.AssigneeID.Set {
		t.AssigneeID = patch.AssigneeID.Value
	}
	if t.AssigneeID != nil {
		if err := u.checkAssignee(ctx, *t.ProjectID, *t.AssigneeID); err != nil {
			if patch.AssigneeID.Set || !errors.Is(err, consts.ErrInvalidInput) {
				return old, err
			}
			t.AssigneeID = nil // the move left the assignee outside the new project
		}
	}
	if !eqPtr(old.AssigneeID, t.AssigneeID) {
		changes = append(changes, consts.FieldAssignee)
		t.AssignerID = nil
		if t.AssigneeID != nil {
			t.AssignerID = &userID // rule 6: whoever sets the assignee is the assigner
		}
	}
	if len(changes) == 0 {
		return t, nil
	}

	action := consts.ActivityTaskUpdated
	if status.IsDone && !old.Done {
		action = consts.ActivityTaskCompleted
	}
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if t, err = u.tasks.Update(ctx, t); err != nil {
			return err
		}
		detail := taskDetail(t, status.Name, changes)
		if err := record(ctx, u.activity, t.ProjectID, userID, action, detail); err != nil {
			return err
		}
		if !eqPtr(old.ProjectID, t.ProjectID) { // moved: the old project's feed hears about it too
			if err := record(ctx, u.activity, old.ProjectID, userID, action, detail); err != nil {
				return err
			}
		}
		if !eqPtr(old.AssigneeID, t.AssigneeID) {
			return u.notifyAssigned(ctx, t, userID)
		}
		if !eqPtr(old.DueDate, t.DueDate) && t.AssigneeID != nil {
			return notify(ctx, u.notes, domain.NewNotification{
				UserID: *t.AssigneeID, Kind: consts.NotifyDeadlineChanged, ActorID: userID, ProjectID: *t.ProjectID,
				TaskID: &t.ID, Detail: map[string]any{consts.DetailTitle: t.Title, consts.DetailDueDate: t.DueDate},
			})
		}
		return nil
	})
	return t, err
}

func (u *TaskUcase) Delete(ctx context.Context, userID, id string) error {
	t, err := u.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	return u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := u.tasks.Delete(ctx, id); err != nil {
			return err
		}
		return record(ctx, u.activity, t.ProjectID, userID, consts.ActivityTaskDeleted, taskDetail(t, "", nil))
	})
}

// pickStatus returns the status to save for a task in projectID. want is kept when it belongs to the
// project's top-level project; done (the checkbox) picks the first done or not-done status instead.
// A blank or foreign want falls back to the first status, so a moved task lands in the first column.
func (u *TaskUcase) pickStatus(ctx context.Context, projectID, want string, done *bool) (domain.Status, error) {
	list, err := u.statuses.List(ctx, projectID)
	if err != nil {
		return domain.Status{}, err
	}
	if len(list) == 0 {
		return domain.Status{}, fmt.Errorf("%w: project has no statuses", consts.ErrInvalidInput)
	}
	if done != nil {
		for _, s := range list {
			if s.ID == want && s.IsDone == *done {
				return s, nil // already in a status of the asked kind
			}
		}
		for _, s := range list {
			if s.IsDone == *done {
				return s, nil
			}
		}
		return domain.Status{}, fmt.Errorf("%w: project has no status for that", consts.ErrInvalidInput)
	}
	for _, s := range list {
		if s.ID == want {
			return s, nil
		}
	}
	return list[0], nil
}

// checkAssignee: a task can only go to a member of its project.
func (u *TaskUcase) checkAssignee(ctx context.Context, projectID, assigneeID string) error {
	_, err := u.members.Role(ctx, projectID, assigneeID)
	if errors.Is(err, consts.ErrNotFound) {
		return fmt.Errorf("%w: assignee must be a project member", consts.ErrInvalidInput)
	}
	return err
}

func (u *TaskUcase) notifyAssigned(ctx context.Context, t domain.Task, actorID string) error {
	if t.AssigneeID == nil {
		return nil
	}
	return notify(ctx, u.notes, domain.NewNotification{
		UserID: *t.AssigneeID, Kind: consts.NotifyAssigned, ActorID: actorID, ProjectID: *t.ProjectID,
		TaskID: &t.ID, Detail: map[string]any{consts.DetailTitle: t.Title, consts.DetailDueDate: t.DueDate},
	})
}

// taskDetail is an activity line's detail; status is the status's name, as it was at the time.
func taskDetail(t domain.Task, status string, changes []string) map[string]any {
	d := map[string]any{consts.DetailTaskID: t.ID, consts.DetailTitle: t.Title,
		consts.DetailStatus: status, consts.DetailAssign: t.AssigneeID}
	if changes != nil {
		d[consts.DetailChanges] = changes
	}
	return d
}
