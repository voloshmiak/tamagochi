-- +goose Up
-- Аватар гравця (FR-AUTH-05): id готового аватара, перелік — auth.Avatars.
ALTER TABLE users ADD COLUMN avatar text NOT NULL DEFAULT 'cat';

-- +goose Down
ALTER TABLE users DROP COLUMN avatar;