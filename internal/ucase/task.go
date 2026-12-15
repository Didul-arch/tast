package ucase

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
	desc, err := cleanOptional(in.Description, consts.FieldDesc, consts.TaskDescMaxLen)
	if err != nil {
		return domain.Task{}, err
	}
	if err := requireProject(in.ProjectID); err != nil {
		return domain.Task{}, err
	}
	if _, err := requireRole(ctx, u.members, *in.ProjectID, userID); err != nil {
		return domain.Task{}, err
	}
	if err := checkDates(in.StartDate, in.DueDate); err != nil {
		return domain.Task{}, err
	}
	links := taskLinks{blockers: &in.BlockedBy, notes: &in.NoteIDs, files: &in.FileIDs}
	if err := u.checkLinks(ctx, *in.ProjectID, "", &links); err != nil {
		return domain.Task{}, err
	}
	status, err := u.pickStatus(ctx, *in.ProjectID, in.StatusID, nil)
	if err != nil {
		return domain.Task{}, err
	}
	t := domain.Task{
		ProjectID: in.ProjectID, CreatedBy: userID, Title: title, Description: desc,
		StatusID: status.ID, StartDate: in.StartDate, DueDate: in.DueDate, IsToday: in.IsToday,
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
		if err := u.tasks.SetLinks(ctx, t.ID, links.blockers, links.notes, links.files); err != nil {
			return err
		}
		if t, err = u.tasks.Get(ctx, t.ID); err != nil {
			return err
		}
		if t, _, err = u.fit(ctx, t, userID, false); err != nil { // starts after what it waits on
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
		desc, err := cleanOptional(patch.Description.Value, consts.FieldDesc, consts.TaskDescMaxLen)
		if err != nil {
			return old, err
		}
		if !eqPtr(desc, t.Description) {
			t.Description, changes = desc, append(changes, consts.FieldDesc)
		}
	}
	movedRoot := false
	if patch.ProjectID.Set && !eqPtr(patch.ProjectID.Value, t.ProjectID) {
		if err := requireProject(patch.ProjectID.Value); err != nil {
			return old, err
		}
		if _, err := requireRole(ctx, u.members, *patch.ProjectID.Value, userID); err != nil {
			return old, err
		}
		n, err := u.tasks.CountInRoot(ctx, tableTasks, *patch.ProjectID.Value, []string{t.ID})
		if err != nil {
			return old, err
		}
		movedRoot = n == 0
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
	if patch.StartDate.Set && !eqPtr(patch.StartDate.Value, t.StartDate) {
		t.StartDate, changes = patch.StartDate.Value, append(changes, consts.FieldStart)
	}
	if patch.DueDate.Set && !eqPtr(patch.DueDate.Value, t.DueDate) {
		t.DueDate, changes = patch.DueDate.Value, append(changes, consts.FieldDueDate)
	}
	if err := checkDates(t.StartDate, t.DueDate); err != nil {
		return old, err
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

	// Links: lists in the patch replace the saved ones. A move to another top-level project
	// drops every link, since blockers and documents must stay inside one project.
	links := taskLinks{blockers: patch.BlockedBy, notes: patch.NoteIDs, files: patch.FileIDs}
	if err := u.checkLinks(ctx, *t.ProjectID, t.ID, &links); err != nil {
		return old, err
	}
	if links.blockers != nil && !sameSet(*links.blockers, old.BlockedBy) {
		changes = append(changes, consts.FieldBlocked)
	}
	newDocs := 0
	if links.notes != nil {
		newDocs += len(added(old.NoteIDs, *links.notes))
	}
	if links.files != nil {
		newDocs += len(added(old.FileIDs, *links.files))
	}
	docsChanged := (links.notes != nil && !sameSet(*links.notes, old.NoteIDs)) || (links.files != nil && !sameSet(*links.files, old.FileIDs))
	if docsChanged {
		changes = append(changes, consts.FieldDocs)
	}
	if movedRoot && !contains(changes, consts.FieldBlocked) && len(old.BlockedBy) > 0 {
		changes = append(changes, consts.FieldBlocked)
	}
	if len(changes) == 0 {
		return t, nil
	}

	action := consts.ActivityTaskUpdated
	finished := status.IsDone && !old.Done
	if finished {
		action = consts.ActivityTaskCompleted
	}
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := u.tasks.Update(ctx, t); err != nil {
			return err
		}
		if movedRoot {
			if err := u.tasks.Unlink(ctx, t.ID); err != nil {
				return err
			}
		}
		if err := u.tasks.SetLinks(ctx, t.ID, links.blockers, links.notes, links.files); err != nil {
			return err
		}
		if t, err = u.tasks.Get(ctx, t.ID); err != nil {
			return err
		}
		// A new blocker that ends later moves this task; moved dates push what waits on it.
		movedSelf, shifted := false, map[string]bool{}
		if contains(changes, consts.FieldBlocked) {
			if t, movedSelf, err = u.fit(ctx, t, userID, false); err != nil {
				return err
			}
			if movedSelf && !contains(changes, consts.FieldDueDate) {
				changes = append(changes, consts.FieldStart, consts.FieldDueDate)
			}
		}
		if movedSelf || !eqPtr(old.StartDate, t.StartDate) || !eqPtr(old.DueDate, t.DueDate) {
			if err := u.pushWaiting(ctx, t, userID, shifted); err != nil {
				return err
			}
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
		return u.notifyChanges(ctx, old, t, userID, finished, newDocs, shifted)
	})
	return t, err
}

// notifyChanges tells people what an update means for them: a new assignee, a moved deadline
// (to the assignee, and to whoever waits on this task), the last blocker done, documents linked.
// shifted: waiting tasks that moved; their assignees already heard their own new deadline.
func (u *TaskUcase) notifyChanges(ctx context.Context, old, t domain.Task, actorID string, finished bool, newDocs int, shifted map[string]bool) error {
	if !eqPtr(old.AssigneeID, t.AssigneeID) {
		if err := u.notifyAssigned(ctx, t, actorID); err != nil {
			return err
		}
	} else if t.AssigneeID != nil {
		if !eqPtr(old.DueDate, t.DueDate) {
			if err := notify(ctx, u.notes, domain.NewNotification{
				UserID: *t.AssigneeID, Kind: consts.NotifyDeadlineChanged, ActorID: actorID, ProjectID: *t.ProjectID,
				TaskID: &t.ID, Detail: map[string]any{consts.DetailTitle: t.Title, consts.DetailDueDate: t.DueDate},
			}); err != nil {
				return err
			}
		}
		if newDocs > 0 {
			if err := notify(ctx, u.notes, domain.NewNotification{
				UserID: *t.AssigneeID, Kind: consts.NotifyFileLinked, ActorID: actorID, ProjectID: *t.ProjectID,
				TaskID: &t.ID, Detail: map[string]any{consts.DetailTitle: t.Title, consts.DetailCount: newDocs},
			}); err != nil {
				return err
			}
		}
	}
	deadlineMoved := !eqPtr(old.DueDate, t.DueDate)
	if !finished && !deadlineMoved {
		return nil
	}
	waiting, err := u.tasks.Waiting(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, w := range waiting {
		if w.AssigneeID == nil || w.Done {
			continue
		}
		if deadlineMoved && !shifted[w.ID] && !eqPtr(w.AssigneeID, t.AssigneeID) { // the assignee already heard above
			if err := notify(ctx, u.notes, domain.NewNotification{
				UserID: *w.AssigneeID, Kind: consts.NotifyDeadlineChanged, ActorID: actorID, ProjectID: *t.ProjectID,
				TaskID: &t.ID, Detail: map[string]any{consts.DetailTitle: t.Title, consts.DetailDueDate: t.DueDate, consts.DetailWaiting: w.Title},
			}); err != nil {
				return err
			}
		}
		if finished {
			if err := u.notifyIfReady(ctx, w, actorID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Scheduling: a task starts after the open tasks it waits on end. When it doesn't (a blocker's
// dates moved later, or a new blocker ends later), it moves later by the days needed, keeping its
// length, and so do the tasks waiting on it. Nothing moves earlier on its own; undated tasks stay.

// span gives a task's first and last day; a task with one date lasts that one day.
func span(t domain.Task) (start, end *domain.Date) {
	start, end = t.StartDate, t.DueDate
	if start == nil {
		start = end
	}
	if end == nil {
		end = start
	}
	return start, end
}

// daysToFit is how many days a task starting on start must move to begin after latest ends.
func daysToFit(start, latest domain.Date) int {
	if start.After(latest.Time) {
		return 0
	}
	return int(latest.Sub(start.Time).Hours()/24) + 1
}

// fit moves w after its open blockers if needed and saves it. tell: notify w's assignee.
func (u *TaskUcase) fit(ctx context.Context, w domain.Task, actorID string, tell bool) (domain.Task, bool, error) {
	start, _ := span(w)
	if w.Done || start == nil {
		return w, false, nil
	}
	days := 0
	for _, id := range w.BlockedBy {
		b, err := u.tasks.Get(ctx, id)
		if err != nil {
			return w, false, err
		}
		if _, end := span(b); !b.Done && end != nil {
			days = max(days, daysToFit(*start, *end))
		}
	}
	if days == 0 {
		return w, false, nil
	}
	shift := func(d *domain.Date) *domain.Date {
		if d == nil {
			return nil
		}
		return &domain.Date{Time: d.AddDate(0, 0, days)}
	}
	w.StartDate, w.DueDate = shift(w.StartDate), shift(w.DueDate)
	w, err := u.tasks.Update(ctx, w)
	if err != nil {
		return w, false, err
	}
	if !tell {
		return w, true, nil
	}
	if err := record(ctx, u.activity, w.ProjectID, actorID, consts.ActivityTaskUpdated,
		taskDetail(w, "", []string{consts.FieldStart, consts.FieldDueDate})); err != nil {
		return w, true, err
	}
	if w.AssigneeID != nil && w.DueDate != nil {
		err = notify(ctx, u.notes, domain.NewNotification{
			UserID: *w.AssigneeID, Kind: consts.NotifyDeadlineChanged, ActorID: actorID, ProjectID: *w.ProjectID,
			TaskID: &w.ID, Detail: map[string]any{consts.DetailTitle: w.Title, consts.DetailDueDate: w.DueDate},
		})
	}
	return w, true, err
}

// pushWaiting fits every task waiting on t, and what waits on those in turn, adding the ones
// that moved to shifted. Links never loop.
func (u *TaskUcase) pushWaiting(ctx context.Context, t domain.Task, actorID string, shifted map[string]bool) error {
	waiting, err := u.tasks.Waiting(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, w := range waiting {
		w, moved, err := u.fit(ctx, w, actorID, true)
		if err != nil {
			return err
		}
		if moved {
			shifted[w.ID] = true
			if err := u.pushWaiting(ctx, w, actorID, shifted); err != nil {
				return err
			}
		}
	}
	return nil
}

// notifyIfReady sends Ready to start when none of w's blockers is open any more.
func (u *TaskUcase) notifyIfReady(ctx context.Context, w domain.Task, actorID string) error {
	if w.AssigneeID == nil || w.Done {
		return nil
	}
	open, err := u.tasks.OpenBlockers(ctx, w.ID)
	if err != nil || open > 0 {
		return err
	}
	return notify(ctx, u.notes, domain.NewNotification{
		UserID: *w.AssigneeID, Kind: consts.NotifyReadyToStart, ActorID: actorID, ProjectID: *w.ProjectID,
		TaskID: &w.ID, Detail: map[string]any{consts.DetailTitle: w.Title, consts.DetailDueDate: w.DueDate},
	})
}

func (u *TaskUcase) Delete(ctx context.Context, userID, id string) error {
	t, err := u.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	return u.tx.WithinTx(ctx, func(ctx context.Context) error {
		waiting, err := u.tasks.Waiting(ctx, id)
		if err != nil {
			return err
		}
		if err := u.tasks.Delete(ctx, id); err != nil {
			return err
		}
		if err := record(ctx, u.activity, t.ProjectID, userID, consts.ActivityTaskDeleted, taskDetail(t, "", nil)); err != nil {
			return err
		}
		if t.Done {
			return nil // waiting tasks already heard when it was finished
		}
		for _, w := range waiting { // deleting an open blocker can leave them free to start
			if err := u.notifyIfReady(ctx, w, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

const (
	tableTasks = "tasks"
	tableNotes = "notes"
	tableFiles = "files"
)

// taskLinks are the lists a create or patch sends; nil means "keep what is saved".
type taskLinks struct{ blockers, notes, files *[]string }

// checkLinks de-duplicates the lists and refuses ones that are too long, point outside the
// task's top-level project, make the task wait on itself, or close a loop.
func (u *TaskUcase) checkLinks(ctx context.Context, projectID, taskID string, l *taskLinks) error {
	for _, c := range []struct {
		ids   *[]string
		table string
		max   int
		field string
	}{
		{l.blockers, tableTasks, consts.MaxBlockers, consts.FieldBlocked},
		{l.notes, tableNotes, consts.MaxTaskDocs, consts.FieldDocs},
		{l.files, tableFiles, consts.MaxTaskDocs, consts.FieldDocs},
	} {
		if c.ids == nil {
			continue
		}
		*c.ids = dedupe(*c.ids)
		if len(*c.ids) == 0 {
			continue
		}
		if len(*c.ids) > c.max {
			return fmt.Errorf("%w: at most %d %s", consts.ErrInvalidInput, c.max, c.field)
		}
		n, err := u.tasks.CountInRoot(ctx, c.table, projectID, *c.ids)
		if err != nil {
			return err
		}
		if n != len(*c.ids) {
			return fmt.Errorf("%w: %s must be in this project", consts.ErrInvalidInput, c.field)
		}
	}
	if l.blockers == nil || len(*l.blockers) == 0 || taskID == "" {
		return nil // a new task has nothing waiting on it yet, so it can't close a loop
	}
	if contains(*l.blockers, taskID) {
		return fmt.Errorf("%w: a task can't wait for itself", consts.ErrInvalidInput)
	}
	loop, err := u.tasks.WouldLoop(ctx, taskID, *l.blockers)
	if err != nil {
		return err
	}
	if loop {
		return fmt.Errorf("%w: that would make tasks wait for each other in a loop", consts.ErrInvalidInput)
	}
	return nil
}

// checkDates: a task can't start after its deadline.
func checkDates(start, due *domain.Date) error {
	if start != nil && due != nil && start.After(due.Time) {
		return fmt.Errorf("%w: the start date is after the deadline", consts.ErrInvalidInput)
	}
	return nil
}

func dedupe(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" && !contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func contains(list []string, s string) bool { return slices.Contains(list, s) }

func sameSet(a, b []string) bool { return len(a) == len(b) && len(added(a, b)) == 0 }

// added returns the items of now that were not in before.
func added(before, now []string) []string {
	var out []string
	for _, id := range now {
		if !contains(before, id) {
			out = append(out, id)
		}
	}
	return out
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
