-- +goose Up

-- A tenant's key is called a key, not an API key.
ALTER TABLE tenants RENAME COLUMN api_key_hash TO key_hash;
ALTER TABLE tenants RENAME CONSTRAINT tenants_api_key_hash_key TO tenants_key_hash_key;

-- +goose Down

ALTER TABLE tenants RENAME CONSTRAINT tenants_key_hash_key TO tenants_api_key_hash_key;
ALTER TABLE tenants RENAME COLUMN key_hash TO api_key_hash;
