-- +goose Up

-- The worker reads pending emails in the order they were received.
DROP INDEX emails_pending_idx;
CREATE INDEX emails_pending_idx ON emails (received_at, id) WHERE status = 'pending';

-- +goose Down

DROP INDEX emails_pending_idx;
CREATE INDEX emails_pending_idx ON emails (id) WHERE status = 'pending';
