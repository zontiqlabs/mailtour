-- Returns no row (pgx.ErrNoRows) if the tenant already has an email with the same SHA-256.
-- name: InsertEmail :one
INSERT INTO emails (id, tenant_id, received_at, envelope_from, from_header, subject, status, sha256, size)
VALUES (@id, @tenant_id, @received_at, @envelope_from, @from_header, @subject, @status, @sha256, @size)
ON CONFLICT (tenant_id, sha256) DO NOTHING
RETURNING *;

-- name: InsertEmailRaw :exec
INSERT INTO email_raw (email_id, data) VALUES (@email_id, @data);

-- name: GetEmail :one
SELECT * FROM emails WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetEmailRaw :one
SELECT r.data FROM email_raw r
JOIN emails e ON e.id = r.email_id
WHERE e.tenant_id = @tenant_id AND e.id = @id;

-- Newest first. The page starts after before_id when given.
-- name: ListEmails :many
SELECT * FROM emails
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id))
ORDER BY id DESC
LIMIT @row_limit;

-- Sets the email back to pending. Returns no row if it does not exist or is already pending.
-- name: RetryEmail :one
UPDATE emails SET status = 'pending'
WHERE tenant_id = @tenant_id AND id = @id AND status <> 'pending'
RETURNING *;
