-- +goose Up
CREATE TABLE trade_offers (
    id          text        PRIMARY KEY,
    from_user   text        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    to_user     text        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    give        jsonb       NOT NULL DEFAULT '{}',
    want        jsonb       NOT NULL DEFAULT '{}',
    status      text        NOT NULL CHECK (status IN ('pending', 'completed', 'failed', 'declined', 'cancelled', 'expired')),
    fail_reason text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    closed_at   timestamptz,
    CHECK (from_user <> to_user)
);

CREATE INDEX trade_offers_from_user_idx ON trade_offers (from_user, created_at DESC);
CREATE INDEX trade_offers_to_user_idx ON trade_offers (to_user, created_at DESC);
CREATE INDEX trade_offers_pending_expires_idx ON trade_offers (expires_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE trade_offers;
