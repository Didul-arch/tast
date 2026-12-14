-- +goose Up
-- Sub-projects (one level deep), custom statuses per top-level project, task description and assigner,
-- every task and note in a project (the capture Inbox goes away), and a notifications Inbox per person.

-- Projects: optional parent; "goal" becomes "description".
ALTER TABLE projects ADD COLUMN parent_id uuid REFERENCES projects (id) ON DELETE CASCADE;
ALTER TABLE projects RENAME COLUMN goal TO description;
CREATE INDEX projects_parent_id_idx ON projects (parent_id);

-- Statuses belong to a top-level project and are shared by its sub-projects.
CREATE TABLE statuses (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name       text NOT NULL,
    color      text NOT NULL,
    position   int  NOT NULL,
    is_done    boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX statuses_project_id_idx ON statuses (project_id, position);

-- Personal project for everyone who still has Inbox items, then move those items into it.
CREATE TEMP TABLE personal (user_id uuid PRIMARY KEY, project_id uuid NOT NULL DEFAULT gen_random_uuid()) ON COMMIT DROP;
INSERT INTO personal (user_id)
SELECT created_by FROM tasks WHERE project_id IS NULL
UNION SELECT author_id FROM notes WHERE project_id IS NULL;
INSERT INTO projects (id, name) SELECT project_id, 'Personal' FROM personal;
INSERT INTO memberships (project_id, user_id, role) SELECT project_id, user_id, 'owner' FROM personal;
UPDATE tasks t SET project_id = p.project_id FROM personal p WHERE t.project_id IS NULL AND t.created_by = p.user_id;
UPDATE notes n SET project_id = p.project_id FROM personal p WHERE n.project_id IS NULL AND n.author_id = p.user_id;

-- Default statuses for every existing project (all are top-level so far).
INSERT INTO statuses (project_id, name, color, position, is_done)
SELECT p.id, s.name, s.color, s.position, s.is_done
FROM projects p
CROSS JOIN (VALUES ('To do', '#71717a', 0, false), ('Doing', '#4f46e5', 1, false),
                   ('In review', '#9333ea', 2, false), ('Done', '#15803d', 3, true)) AS s (name, color, position, is_done);

-- Tasks: status text becomes a status row; add description and assigner.
ALTER TABLE tasks ADD COLUMN status_id uuid REFERENCES statuses (id);
UPDATE tasks t SET status_id = s.id
FROM statuses s
WHERE s.project_id = t.project_id
  AND s.name = CASE t.status WHEN 'doing' THEN 'Doing' WHEN 'done' THEN 'Done' ELSE 'To do' END;
ALTER TABLE tasks ALTER COLUMN status_id SET NOT NULL;
ALTER TABLE tasks DROP COLUMN status;
CREATE INDEX tasks_status_id_idx ON tasks (status_id);

ALTER TABLE tasks ADD COLUMN description text;
ALTER TABLE tasks ADD COLUMN assigner_id uuid REFERENCES users (id) ON DELETE SET NULL;
UPDATE tasks SET assigner_id = created_by WHERE assignee_id IS NOT NULL;

DROP INDEX tasks_inbox_idx;
DROP INDEX notes_inbox_idx;
ALTER TABLE tasks ALTER COLUMN project_id SET NOT NULL;
ALTER TABLE notes ALTER COLUMN project_id SET NOT NULL;

-- One line in someone's Inbox about a change that concerns them.
CREATE TABLE notifications (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text NOT NULL,
    actor_id   uuid REFERENCES users (id) ON DELETE SET NULL,
    project_id uuid REFERENCES projects (id) ON DELETE CASCADE,
    task_id    uuid REFERENCES tasks (id) ON DELETE CASCADE,
    note_id    uuid REFERENCES notes (id) ON DELETE CASCADE,
    detail     jsonb NOT NULL DEFAULT '{}',
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_created_idx ON notifications (user_id, created_at DESC);

-- +goose Down
DROP TABLE notifications;
ALTER TABLE notes ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE tasks ALTER COLUMN project_id DROP NOT NULL;
CREATE INDEX notes_inbox_idx ON notes (author_id) WHERE project_id IS NULL;
CREATE INDEX tasks_inbox_idx ON tasks (created_by) WHERE project_id IS NULL;
ALTER TABLE tasks DROP COLUMN assigner_id;
ALTER TABLE tasks DROP COLUMN description;
ALTER TABLE tasks ADD COLUMN status text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'doing', 'done'));
UPDATE tasks t SET status = CASE WHEN s.is_done THEN 'done' WHEN s.position = 0 THEN 'todo' ELSE 'doing' END
FROM statuses s WHERE s.id = t.status_id;
ALTER TABLE tasks DROP COLUMN status_id;
DROP TABLE statuses;
-- Sub-projects can't be expressed in the old schema: drop them (their tasks and notes go with them).
DELETE FROM projects WHERE parent_id IS NOT NULL;
DROP INDEX projects_parent_id_idx;
ALTER TABLE projects RENAME COLUMN description TO goal;
ALTER TABLE projects DROP COLUMN parent_id;
