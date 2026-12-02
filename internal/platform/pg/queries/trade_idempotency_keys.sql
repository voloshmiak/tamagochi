-- name: ClaimTradeIdempotencyKey :execrows
INSERT INTO trade_idempotency_keys (user_id, key, offer_id, created_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, key) DO NOTHING;

-- name: TradeIdempotencyKeyOffer :one
SELECT offer_id FROM trade_idempotency_keys WHERE user_id = $1 AND key = $2;
