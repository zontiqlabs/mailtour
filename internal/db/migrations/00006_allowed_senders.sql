-- +goose Up

-- Mailboxes allowed to forward emails to a tenant, in lower case.
CREATE TABLE allowed_senders (
    id         uuid PRIMARY KEY,
    tenant_id  uuid        NOT NULL REFERENCES tenants (id),
    email      text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT allowed_senders_tenant_email_key UNIQUE (tenant_id, email)
);

-- +goose Down

DROP TABLE allowed_senders;
