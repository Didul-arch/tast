package ucase

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"tast/internal/consts"
	"tast/internal/domain"
)

type ExportUcase struct {
	tx       TxRunner
	users    UserStore
	projects ProjectStore
	members  MemberStore
	tasks    TaskStore
	notes    NoteStore
	statuses StatusStore
	activity ActivityStore
}

func NewExportUcase(tx TxRunner, users UserStore, projects ProjectStore, members MemberStore,
	tasks TaskStore, notes NoteStore, statuses StatusStore, activity ActivityStore) *ExportUcase {
	return &ExportUcase{tx: tx, users: users, projects: projects, members: members, tasks: tasks, notes: notes,
		statuses: statuses, activity: activity}
}

// JSON returns everything the user can see, for "take your data out anytime": one entry per
// top-level project, with its sub-projects, statuses, members, and every task and note in them.
// ponytail: a few queries per project; fine for personal scale, batch them if exports get slow.
func (u *ExportUcase) JSON(ctx context.Context, userID string, now time.Time) (domain.Export, error) {
	out := domain.Export{ExportedAt: now, Projects: []domain.ExportProject{}}
	var err error
	if out.User, err = u.users.Get(ctx, userID); err != nil {
		return out, err
	}
	projects, err := u.projects.ListForUser(ctx, userID)
	if err != nil {
		return out, err
	}
	var ids []string
	subs := map[string][]domain.Project{}
	for _, p := range projects {
		if p.ParentID == nil {
			ids = append(ids, p.ID)
		} else {
			subs[*p.ParentID] = append(subs[*p.ParentID], p)
		}
	}
	members, err := u.members.ListForProjects(ctx, ids)
	if err != nil {
		return out, err
	}
	for _, p := range projects {
		if p.ParentID != nil {
			continue
		}
		ep := domain.ExportProject{Project: p, SubProjects: subs[p.ID], Members: members[p.ID]}
		if ep.SubProjects == nil {
			ep.SubProjects = []domain.Project{}
		}
		if ep.Statuses, err = u.statuses.List(ctx, p.ID); err != nil {
			return out, err
		}
		if ep.Tasks, err = u.tasks.ListByProject(ctx, p.ID); err != nil {
			return out, err
		}
		if ep.Notes, err = u.notes.ListByProject(ctx, p.ID); err != nil {
			return out, err
		}
		out.Projects = append(out.Projects, ep)
	}
	return out, nil
}

// Vault zips the user's notes as an Obsidian vault: one folder per project, sub-projects nested in their parent's.
func (u *ExportUcase) Vault(ctx context.Context, userID string) ([]byte, error) {
	projects, err := u.projects.ListForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	used := map[string]bool{}
	folders := map[string]string{} // project ID -> folder path

	// Top-level projects first, so a sub-project can nest in its parent's folder.
	for _, top := range []bool{true, false} {
		for _, p := range projects {
			if (p.ParentID == nil) != top {
				continue
			}
			parent := ""
			if p.ParentID != nil {
				parent = folders[*p.ParentID] + "/"
			}
			folders[p.ID] = parent + uniqueName(used, parent, vaultName(p.Name), "")
		}
	}
	for _, p := range projects {
		notes, err := u.notes.ListByProject(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		folder := folders[p.ID]
		for _, n := range notes {
			if *n.ProjectID != p.ID {
				continue // a sub-project's note: written under the sub-project's folder
			}
			name := path.Join(folder, uniqueName(used, folder+"/", vaultName(n.Title), consts.VaultNoteExt))
			w, err := zw.Create(name)
			if err != nil {
				return nil, err
			}
			if _, err := io.WriteString(w, n.Body); err != nil {
				return nil, err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ImportVault turns every .md file in the upload into a note in one place: target is
// ImportTargetNew (a new project named after the vault) or a project ID.
// The upload is either one .zip or the files of a vault folder. Hidden folders like
// .obsidian and non-Markdown files are skipped. All or nothing.
func (u *ExportUcase) ImportVault(ctx context.Context, userID string, uploads []domain.ImportFile, target string) (domain.ImportResult, error) {
	res := domain.ImportResult{Skipped: []string{}}
	files, err := expandZips(uploads)
	if err != nil {
		return res, err
	}
	if len(files) > consts.VaultMaxFiles {
		return res, fmt.Errorf("%w: vault has more than %d files", consts.ErrInvalidInput, consts.VaultMaxFiles)
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Path
	}
	root := commonRoot(names)

	if target == "" {
		target = consts.ImportTargetNew
	}
	var projectID *string
	if target != consts.ImportTargetNew {
		if _, err := requireRole(ctx, u.members, target, userID); err != nil {
			return res, err
		}
		projectID = &target
	}

	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if target == consts.ImportTargetNew {
			name := strings.TrimSuffix(root, "/")
			if name == "" {
				name = vaultNameOf(uploads)
			}
			p, err := createProject(ctx, u.projects, u.members, u.statuses, u.activity, userID,
				domain.NewProject{Name: truncateRunes(name, consts.ProjectNameMaxLen)})
			if err != nil {
				return err
			}
			projectID = &p.ID
			res.ProjectsCreated++
		}
		for _, f := range files {
			title, ok := splitVaultPath(strings.TrimPrefix(f.Path, root))
			if !ok {
				continue
			}
			if len(f.Body) > consts.NoteBodyMaxBytes || !utf8.Valid(f.Body) {
				res.Skipped = append(res.Skipped, f.Path)
				continue
			}
			n, err := u.notes.Create(ctx, domain.Note{
				ProjectID: projectID, AuthorID: userID, Title: truncateRunes(title, consts.NoteTitleMaxLen), Body: string(f.Body),
			})
			if err != nil {
				return err
			}
			if err := record(ctx, u.activity, n.ProjectID, userID, consts.ActivityNoteCreated, noteDetail(n, nil)); err != nil {
				return err
			}
			res.Notes++
		}
		return nil
	})
	return res, err
}

// expandZips replaces each uploaded .zip with the Markdown files inside it.
func expandZips(uploads []domain.ImportFile) ([]domain.ImportFile, error) {
	var out []domain.ImportFile
	for _, up := range uploads {
		if !strings.EqualFold(path.Ext(up.Path), consts.VaultZipExt) {
			out = append(out, up)
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(up.Body), int64(len(up.Body)))
		if err != nil {
			return nil, fmt.Errorf("%w: %s is not a zip", consts.ErrInvalidInput, up.Path)
		}
		if len(zr.File) > consts.VaultMaxFiles {
			return nil, fmt.Errorf("%w: vault has more than %d files", consts.ErrInvalidInput, consts.VaultMaxFiles)
		}
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			if _, ok := splitVaultPath(f.Name); !ok {
				continue // don't read what we'd skip
			}
			body, err := readZipFile(f)
			if err != nil {
				return nil, err
			}
			out = append(out, domain.ImportFile{Path: f.Name, Body: body})
		}
	}
	return out, nil
}

// vaultNameOf names the project after the uploaded zip ("Vault.zip" -> "Vault").
func vaultNameOf(uploads []domain.ImportFile) string {
	if len(uploads) == 1 && strings.EqualFold(path.Ext(uploads[0].Path), consts.VaultZipExt) {
		if name := strings.TrimSuffix(path.Base(uploads[0].Path), path.Ext(uploads[0].Path)); name != "" {
			return name
		}
	}
	return consts.VaultDefaultName
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", consts.ErrInvalidInput, f.Name, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, consts.NoteBodyMaxBytes+1)) // +1 detects oversize without reading it all
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", consts.ErrInvalidInput, f.Name, err)
	}
	return b, nil
}

// splitVaultPath maps a zip entry to its note title.
// ok is false for non-Markdown files and anything under a hidden folder.
func splitVaultPath(name string) (title string, ok bool) {
	clean := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(name, `\`, "/")), "/")
	ext := path.Ext(clean)
	if !strings.EqualFold(ext, consts.VaultNoteExt) {
		return "", false
	}
	parts := strings.Split(clean, "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".") {
			return "", false
		}
	}
	title = strings.TrimSpace(strings.TrimSuffix(parts[len(parts)-1], ext))
	return title, title != ""
}

// commonRoot returns "Vault/" when every file sits inside one top folder (a zipped vault folder), else "".
func commonRoot(names []string) string {
	root := ""
	for _, n := range names {
		first, _, nested := strings.Cut(n, "/")
		if !nested || (root != "" && root != first+"/") {
			return ""
		}
		root = first + "/"
	}
	return root
}

var vaultNameReplacer = strings.NewReplacer(`/`, "-", `\`, "-", `:`, "-", `*`, "-", `?`, "-",
	`"`, "-", `<`, "-", `>`, "-", `|`, "-", "#", "-", "^", "-", "[", "(", "]", ")")

// vaultName makes a title safe as an Obsidian file or folder name.
func vaultName(s string) string {
	s = strings.Trim(vaultNameReplacer.Replace(s), " .")
	if s == "" {
		return consts.VaultUntitled
	}
	return s
}

// uniqueName returns name+ext, or "name (2)"+ext and so on if prefix+that is already used.
func uniqueName(used map[string]bool, prefix, name, ext string) string {
	for i := 1; ; i++ {
		candidate := name
		if i > 1 {
			candidate = fmt.Sprintf("%s (%d)", name, i)
		}
		key := strings.ToLower(prefix + candidate + ext)
		if !used[key] {
			used[key] = true
			return candidate + ext
		}
	}
}
