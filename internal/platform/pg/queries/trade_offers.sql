-- name: CreateTradeOffer :exec
INSERT INTO trade_offers (id, from_user, to_user, give, want, status, fail_reason, created_at, expires_at, closed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: TradeOfferByIDForUpdate :one
SELECT * FROM trade_offers WHERE id = $1 FOR UPDATE;

-- name: UpdateTradeOffer :execrows
UPDATE trade_offers SET status = $2, fail_reason = $3, closed_at = $4 WHERE id = $1;

-- name: TradeOffersByUser :many
SELECT * FROM trade_offers
WHERE from_user = sqlc.arg(user_id) OR to_user = sqlc.arg(user_id)
ORDER BY created_at DESC, id;

-- name: PendingExpiredTradeOffers :many
SELECT id FROM trade_offers
WHERE status = 'pending' AND expires_at <= sqlc.arg(now)
ORDER BY expires_at, id;
