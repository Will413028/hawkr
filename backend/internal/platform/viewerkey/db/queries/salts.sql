-- name: InsertSalt :exec
INSERT INTO viewerkey.daily_salts (salt_day, salt) VALUES (sqlc.arg(salt_day), sqlc.arg(salt))
ON CONFLICT (salt_day) DO NOTHING;

-- name: GetSalt :one
SELECT salt FROM viewerkey.daily_salts WHERE salt_day = sqlc.arg(salt_day);

-- name: DeleteSaltsBefore :execrows
DELETE FROM viewerkey.daily_salts WHERE salt_day < sqlc.arg(before_day);
