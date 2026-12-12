-- +goose Up

CREATE TABLE tenants (
    id           uuid PRIMARY KEY,
    name         text        NOT NULL CHECK (name <> ''),
    time_zone    text        NOT NULL,
    inbound_tag  text        NOT NULL UNIQUE,
    disabled     boolean     NOT NULL DEFAULT false,
    api_key_hash bytea       NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tours (
    id         uuid PRIMARY KEY,
    tenant_id  uuid        NOT NULL REFERENCES tenants (id),
    name       text        NOT NULL CHECK (name <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Tour names are unique within a tenant, ignoring case.
CREATE UNIQUE INDEX tours_tenant_name_key ON tours (tenant_id, lower(name));

CREATE TABLE bookings (
    id               uuid PRIMARY KEY,
    tenant_id        uuid        NOT NULL REFERENCES tenants (id),
    -- RESTRICT: a tour cannot be deleted while bookings refer to it.
    tour_id          uuid        NOT NULL REFERENCES tours (id) ON DELETE RESTRICT,
    status           text        NOT NULL CHECK (status IN ('active', 'canceled')),
    activity_time    timestamptz NOT NULL,
    adults           integer     NOT NULL CHECK (adults >= 0),
    children         integer     NOT NULL CHECK (children >= 0),
    infants          integer     NOT NULL CHECK (infants >= 0),
    seniors          integer     NOT NULL CHECK (seniors >= 0),
    customer_name    text,
    customer_phone   text,
    customer_email   text,
    pickup_address   text,
    source_platform  text,
    source_reference text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (adults + children + infants + seniors >= 1),
    CHECK ((source_platform IS NULL) = (source_reference IS NULL))
);

CREATE INDEX bookings_tenant_activity_idx ON bookings (tenant_id, activity_time, id);
CREATE UNIQUE INDEX bookings_tenant_source_key ON bookings (tenant_id, source_platform, source_reference)
    WHERE source_platform IS NOT NULL;

CREATE TABLE emails (
    id            uuid PRIMARY KEY,
    tenant_id     uuid        NOT NULL REFERENCES tenants (id),
    received_at   timestamptz NOT NULL,
    envelope_from text        NOT NULL,
    from_header   text        NOT NULL,
    subject       text        NOT NULL,
    status        text        NOT NULL CHECK (status IN ('pending', 'processed', 'failed')),
    -- SHA-256 of the raw email: the same email received twice for a tenant is a duplicate.
    sha256        bytea       NOT NULL,
    -- Size of the raw email in bytes.
    size          bigint      NOT NULL,
    UNIQUE (tenant_id, sha256)
);

CREATE INDEX emails_tenant_id_idx ON emails (tenant_id, id DESC);
CREATE INDEX emails_pending_idx ON emails (id) WHERE status = 'pending';

-- The raw emails, apart from emails so that listing emails never reads them.
CREATE TABLE email_raw (
    email_id uuid  PRIMARY KEY REFERENCES emails (id),
    data     bytea COMPRESSION lz4 NOT NULL
);

-- +goose Down

DROP TABLE email_raw;
DROP TABLE emails;
DROP TABLE bookings;
DROP TABLE tours;
DROP TABLE tenants;
