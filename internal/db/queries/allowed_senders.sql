-- name: CreateAllowedSender :one
INSERT INTO allowed_senders (id, tenant_id, email)
VALUES (@id, @tenant_id, @email)
RETURNING *;

-- name: ListAllowedSenders :many
SELECT * FROM allowed_senders WHERE tenant_id = @tenant_id ORDER BY id;

-- name: DeleteAllowedSender :execrows
DELETE FROM allowed_senders WHERE tenant_id = @tenant_id AND id = @id;

-- name: AllowedSenderExists :one
SELECT EXISTS (SELECT 1 FROM allowed_senders WHERE tenant_id = @tenant_id AND email = @email);
