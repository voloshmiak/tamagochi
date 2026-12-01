-- +goose Up
CREATE TABLE friendships (
                             from_user  text        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
                             to_user    text        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
                             status     text        NOT NULL CHECK (status IN ('pending', 'accepted', 'blocked')),
                             created_at timestamptz NOT NULL,
                             PRIMARY KEY (from_user, to_user),
                             CHECK (from_user <> to_user)
);

-- одна пара гравців — один запис, хоч би хто з них надіслав запит першим
CREATE UNIQUE INDEX friendships_pair_key ON friendships (LEAST(from_user, to_user), GREATEST(from_user, to_user));
CREATE INDEX friendships_to_user_idx ON friendships (to_user);

-- +goose Down
DROP TABLE friendships;