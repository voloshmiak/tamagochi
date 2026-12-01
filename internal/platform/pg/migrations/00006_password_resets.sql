-- +goose Up
-- Посилання на скидання пароля (FR-AUTH-04): зберігаємо лише SHA-256 токена, посилання діє 1 годину й одноразове.
CREATE TABLE password_resets (
    token_hash text        PRIMARY KEY,
    user_id    text        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE INDEX password_resets_user_id_idx ON password_resets (user_id);

-- +goose Down
DROP TABLE password_resets;