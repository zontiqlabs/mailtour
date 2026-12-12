-- name: CreateTenant :one
INSERT INTO tenants (id, name, time_zone, inbound_tag, disabled, api_key_hash)
VALUES (@id, @name, @time_zone, @inbound_tag, @disabled, @api_key_hash)
RETURNING *;

-- name: ListTenants :many
SELECT * FROM tenants ORDER BY id;

-- name: GetTenant :one
SELECT * FROM tenants WHERE id = @id;

-- name: GetTenantForUpdate :one
SELECT * FROM tenants WHERE id = @id FOR UPDATE;

-- name: GetTenantByKeyHash :one
SELECT * FROM tenants WHERE api_key_hash = @api_key_hash;

-- name: GetTenantByInboundTag :one
SELECT * FROM tenants WHERE inbound_tag = @inbound_tag;

-- name: UpdateTenant :one
UPDATE tenants
SET name = @name, time_zone = @time_zone, disabled = @disabled
WHERE id = @id
RETURNING *;

-- name: SetTenantKeyHash :execrows
UPDATE tenants SET api_key_hash = @api_key_hash WHERE id = @id;
