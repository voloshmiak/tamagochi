-- name: CreatePasswordReset :exec
INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3);

-- name: ConsumePasswordReset :one
DELETE FROM password_resets WHERE token_hash = $1
RETURNING token_hash, user_id, expires_at;

-- name: PasswordResetExpiringAfter :one
SELECT EXISTS (
    SELECT 1 FROM password_resets WHERE user_id = sqlc.arg(user_id) AND expires_at > sqlc.arg(after)
);

-- name: DeletePasswordResets :exec
DELETE FROM password_resets WHERE user_id = $1;