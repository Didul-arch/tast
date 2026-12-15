-- +goose Up
-- A pinned note or file stays at the top of its project's documents, linked to a task or not.
ALTER TABLE notes ADD COLUMN pinned boolean NOT NULL DEFAULT false;
ALTER TABLE files ADD COLUMN pinned boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE files DROP COLUMN pinned;
ALTER TABLE notes DROP COLUMN pinned;
