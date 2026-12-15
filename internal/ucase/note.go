package ucase

import (
	"context"
	"fmt"

	"tast/internal/consts"
	"tast/internal/domain"
)

type NoteUcase struct {
	tx       TxRunner
	notes    NoteStore
	members  MemberStore
	activity ActivityStore
	notify   NotificationStore
	md       MarkdownRenderer
}

func NewNoteUcase(tx TxRunner, notes NoteStore, members MemberStore, activity ActivityStore,
	notifications NotificationStore, md MarkdownRenderer) *NoteUcase {
	return &NoteUcase{tx: tx, notes: notes, members: members, activity: activity, notify: notifications, md: md}
}

func (u *NoteUcase) ListByProject(ctx context.Context, userID, projectID string) ([]domain.Note, error) {
	if _, err := requireRole(ctx, u.members, projectID, userID); err != nil {
		return nil, err
	}
	return u.notes.ListByProject(ctx, projectID)
}

func (u *NoteUcase) Create(ctx context.Context, userID string, in domain.NewNote) (domain.Note, error) {
	title, err := cleanText(in.Title, consts.FieldTitle, consts.NoteTitleMaxLen)
	if err != nil {
		return domain.Note{}, err
	}
	if err := checkBody(in.Body); err != nil {
		return domain.Note{}, err
	}
	if err := requireProject(in.ProjectID); err != nil {
		return domain.Note{}, err
	}
	if _, err := requireRole(ctx, u.members, *in.ProjectID, userID); err != nil {
		return domain.Note{}, err
	}
	n := domain.Note{ProjectID: in.ProjectID, AuthorID: userID, Title: title, Body: in.Body}
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if n, err = u.notes.Create(ctx, n); err != nil {
			return err
		}
		return record(ctx, u.activity, n.ProjectID, userID, consts.ActivityNoteCreated, noteDetail(n, nil))
	})
	return n, err
}

// Get returns the note with its sanitized HTML render.
func (u *NoteUcase) Get(ctx context.Context, userID, id string) (domain.Note, error) {
	n, err := u.load(ctx, userID, id)
	if err != nil {
		return n, err
	}
	n.BodyHTML, err = u.md.Render(n.Body)
	return n, err
}

func (u *NoteUcase) Update(ctx context.Context, userID, id string, patch domain.NotePatch) (domain.Note, error) {
	n, err := u.load(ctx, userID, id)
	if err != nil {
		return n, err
	}
	old := n
	var changes []string

	if patch.Title != nil {
		title, err := cleanText(*patch.Title, consts.FieldTitle, consts.NoteTitleMaxLen)
		if err != nil {
			return old, err
		}
		if title != n.Title {
			n.Title, changes = title, append(changes, consts.FieldTitle)
		}
	}
	if patch.Body != nil && *patch.Body != n.Body {
		if err := checkBody(*patch.Body); err != nil {
			return old, err
		}
		n.Body, changes = *patch.Body, append(changes, consts.FieldBody)
	}
	if patch.ProjectID.Set && !eqPtr(patch.ProjectID.Value, n.ProjectID) {
		if err := requireProject(patch.ProjectID.Value); err != nil {
			return old, err
		}
		if _, err := requireRole(ctx, u.members, *patch.ProjectID.Value, userID); err != nil {
			return old, err
		}
		n.ProjectID, changes = patch.ProjectID.Value, append(changes, consts.FieldProject)
	}
	if len(changes) == 0 {
		return n, nil
	}

	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if n, err = u.notes.Update(ctx, n); err != nil {
			return err
		}
		detail := noteDetail(n, changes)
		if err := record(ctx, u.activity, n.ProjectID, userID, consts.ActivityNoteUpdated, detail); err != nil {
			return err
		}
		if !eqPtr(old.ProjectID, n.ProjectID) {
			if err := record(ctx, u.activity, old.ProjectID, userID, consts.ActivityNoteUpdated, detail); err != nil {
				return err
			}
		}
		return notify(ctx, u.notify, domain.NewNotification{UserID: n.AuthorID, Kind: consts.NotifyNoteEdited, ActorID: userID,
			ProjectID: *n.ProjectID, NoteID: &n.ID, Detail: map[string]any{consts.DetailTitle: n.Title}})
	})
	return n, err
}

func (u *NoteUcase) Delete(ctx context.Context, userID, id string) error {
	n, err := u.load(ctx, userID, id)
	if err != nil {
		return err
	}
	return u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := u.notes.Delete(ctx, id); err != nil {
			return err
		}
		return record(ctx, u.activity, n.ProjectID, userID, consts.ActivityNoteDeleted, noteDetail(n, nil))
	})
}

func (u *NoteUcase) load(ctx context.Context, userID, id string) (domain.Note, error) {
	n, err := u.notes.Get(ctx, id)
	if err != nil {
		return n, err
	}
	_, err = requireRole(ctx, u.members, *n.ProjectID, userID)
	return n, err
}

func checkBody(body string) error {
	if len(body) > consts.NoteBodyMaxBytes {
		return fmt.Errorf("%w: %s is larger than %d bytes", consts.ErrInvalidInput, consts.FieldBody, consts.NoteBodyMaxBytes)
	}
	return nil
}

func noteDetail(n domain.Note, changes []string) map[string]any {
	d := map[string]any{consts.DetailNoteID: n.ID, consts.DetailTitle: n.Title}
	if changes != nil {
		d[consts.DetailChanges] = changes
	}
	return d
}

// Pin keeps the note at the top of its project's documents (or lets it go back in line).
func (u *NoteUcase) Pin(ctx context.Context, userID, id string, pinned bool) error {
	if _, err := u.load(ctx, userID, id); err != nil {
		return err
	}
	return u.notes.SetPinned(ctx, id, pinned)
}
