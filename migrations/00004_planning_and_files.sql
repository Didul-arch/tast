-- +goose Up
-- MVP 2: start dates, blocked-by links, uploaded files, and documents (notes or files) linked to tasks.

ALTER TABLE tasks ADD COLUMN start_date date;

-- task_id waits for blocker_id. Both sit in the same top-level project; the server refuses loops.
CREATE TABLE task_blockers (
    task_id    uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    blocker_id uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, blocker_id),
    CHECK (task_id <> blocker_id)
);
CREATE INDEX task_blockers_blocker_idx ON task_blockers (blocker_id);

-- Uploaded PDFs and images. The bytes live in object storage under object_key.
CREATE TABLE files (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    uploader_id uuid REFERENCES users (id) ON DELETE SET NULL,
    name        text NOT NULL,
    mime        text NOT NULL,
    size        bigint NOT NULL,
    object_key  text NOT NULL UNIQUE,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX files_project_id_idx ON files (project_id);

CREATE TABLE task_notes (
    task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    note_id uuid NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, note_id)
);
CREATE INDEX task_notes_note_idx ON task_notes (note_id);

CREATE TABLE task_files (
    task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    file_id uuid NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, file_id)
);
CREATE INDEX task_files_file_idx ON task_files (file_id);

-- +goose Down
DROP TABLE task_files;
DROP TABLE task_notes;
DROP TABLE files;
DROP TABLE task_blockers;
ALTER TABLE tasks DROP COLUMN start_date;
