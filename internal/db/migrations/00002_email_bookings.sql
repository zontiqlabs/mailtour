-- +goose Up

-- Bookings come only from emails: every booking has a platform and a reference. SET NOT NULL fails
-- if a booking made through the API still exists, rather than deleting it.
DROP INDEX bookings_tenant_source_key;
ALTER TABLE bookings DROP CONSTRAINT bookings_check1;
ALTER TABLE bookings RENAME COLUMN source_platform TO platform;
ALTER TABLE bookings RENAME COLUMN source_reference TO reference;
ALTER TABLE bookings ALTER COLUMN platform SET NOT NULL, ALTER COLUMN reference SET NOT NULL;
ALTER TABLE bookings ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
UPDATE bookings SET updated_at = created_at;
CREATE UNIQUE INDEX bookings_tenant_reference_key ON bookings (tenant_id, platform, reference);

ALTER TABLE emails
    ADD COLUMN failure_reason    text,
    ADD COLUMN processed_at      timestamptz,
    -- The model that read the email, its answer and token usage. Not shown in the API.
    ADD COLUMN llm_model         text,
    ADD COLUMN llm_answer        jsonb,
    ADD COLUMN llm_input_tokens  integer,
    ADD COLUMN llm_output_tokens integer;
-- Until now emails failed only when the tenant was disabled.
UPDATE emails SET failure_reason = 'the tenant was disabled' WHERE status = 'failed';
ALTER TABLE emails ADD CONSTRAINT emails_failure_reason_check
    CHECK ((status = 'failed') = (failure_reason IS NOT NULL));

-- What each email did to a booking, oldest first by id.
CREATE TABLE booking_changes (
    id         uuid PRIMARY KEY,
    tenant_id  uuid        NOT NULL REFERENCES tenants (id),
    booking_id uuid        NOT NULL REFERENCES bookings (id),
    email_id   uuid        NOT NULL REFERENCES emails (id),
    action     text        NOT NULL CHECK (action IN ('create', 'update', 'cancel')),
    summary    text        NOT NULL,
    -- [{"field": "activityTime", "from": ..., "to": ...}]
    fields     jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX booking_changes_booking_idx ON booking_changes (tenant_id, booking_id, id);

-- +goose Down

DROP TABLE booking_changes;

ALTER TABLE emails
    DROP CONSTRAINT emails_failure_reason_check,
    DROP COLUMN failure_reason,
    DROP COLUMN processed_at,
    DROP COLUMN llm_model,
    DROP COLUMN llm_answer,
    DROP COLUMN llm_input_tokens,
    DROP COLUMN llm_output_tokens;

DROP INDEX bookings_tenant_reference_key;
ALTER TABLE bookings DROP COLUMN updated_at;
ALTER TABLE bookings ALTER COLUMN platform DROP NOT NULL, ALTER COLUMN reference DROP NOT NULL;
ALTER TABLE bookings RENAME COLUMN platform TO source_platform;
ALTER TABLE bookings RENAME COLUMN reference TO source_reference;
ALTER TABLE bookings ADD CONSTRAINT bookings_check1
    CHECK ((source_platform IS NULL) = (source_reference IS NULL));
CREATE UNIQUE INDEX bookings_tenant_source_key ON bookings (tenant_id, source_platform, source_reference)
    WHERE source_platform IS NOT NULL;
