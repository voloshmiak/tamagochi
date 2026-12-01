-- name: CreateFriendship :exec
INSERT INTO friendships (from_user, to_user, status, created_at)
VALUES ($1, $2, $3, $4);

-- name: FriendshipBetween :one
SELECT * FROM friendships
WHERE (from_user = sqlc.arg(user_a) AND to_user = sqlc.arg(user_b))
   OR (from_user = sqlc.arg(user_b) AND to_user = sqlc.arg(user_a));

-- name: IncomingFriendRequests :many
SELECT * FROM friendships
WHERE to_user = $1 AND status = 'pending'
ORDER BY created_at DESC;

-- name: AcceptFriendRequest :execrows
UPDATE friendships SET status = 'accepted'
WHERE from_user = $1 AND to_user = $2 AND status = 'pending';

-- name: DeleteFriendRequest :execrows
DELETE FROM friendships
WHERE from_user = $1 AND to_user = $2 AND status = 'pending';