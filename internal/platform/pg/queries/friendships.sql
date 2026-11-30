INSERT INTO friendships (from_user, to_user, status, created_at)
VALUES ($1, $2, $3, $4);

SELECT * FROM friendships
WHERE (from_user = sqlc.arg(user_a) AND to_user = sqlc.arg(user_b))
   OR (from_user = sqlc.arg(user_b) AND to_user = sqlc.arg(user_a));