-- +goose Up

-- For listing bookings newest created or updated first.
CREATE INDEX bookings_tenant_created_idx ON bookings (tenant_id, created_at, id);
CREATE INDEX bookings_tenant_updated_idx ON bookings (tenant_id, updated_at, id);

-- +goose Down
DROP INDEX bookings_tenant_updated_idx;
DROP INDEX bookings_tenant_created_idx;
