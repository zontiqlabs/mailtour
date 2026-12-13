-- Returns no row (pgx.ErrNoRows) if the tenant already has an email with the same Message-ID.
-- name: InsertEmail :one
INSERT INTO emails (id, tenant_id, received_at, message_id, envelope_from, from_header, subject, status, failure_reason, processed_at, size)
VALUES (@id, @tenant_id, @received_at, @message_id, @envelope_from, @from_header, @subject, @status, @failure_reason, @processed_at, @size)
ON CONFLICT (tenant_id, message_id) DO NOTHING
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
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id))
ORDER BY id DESC
LIMIT @row_limit;

-- name: LockPendingEmail :one
SELECT * FROM emails WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending' FOR UPDATE;

-- Records how reading the email ended. Returns 0 if the email is no longer pending.
-- name: FinishEmail :execrows
UPDATE emails SET
    status = @status,
    failure_reason = @failure_reason,
    processed_at = now(),
    llm_model = @llm_model,
    llm_answer = @llm_answer,
    llm_input_tokens = @llm_input_tokens,
    llm_output_tokens = @llm_output_tokens
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending';

-- The oldest pending email of any tenant: the next one to read. Only the worker uses it.
-- name: NextPendingEmail :one
SELECT * FROM emails WHERE status = 'pending' ORDER BY received_at, id LIMIT 1;
