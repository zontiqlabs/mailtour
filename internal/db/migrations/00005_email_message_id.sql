-- +goose Up

-- A retried delivery can differ in its added headers, so emails are told apart by Message-ID,
-- not by a hash of the raw email.
ALTER TABLE emails ADD COLUMN message_id text;

-- Only the header section, up to the first empty line, is searched.
UPDATE emails e SET message_id = substring(
    regexp_replace(encode(r.data, 'escape'), '\n\r?\n.*', '')
    FROM '(?in)^message-id:[ \t]*(<[^>\r\n]*>)')
FROM email_raw r
WHERE r.email_id = e.id;

-- Emails without a readable Message-ID, and the later copies of the same Message-ID, get a
-- unique placeholder.
UPDATE emails e SET message_id = '<legacy-' || e.id || '@tourgarden>'
FROM (
    SELECT id, row_number() OVER (PARTITION BY tenant_id, message_id ORDER BY id) AS n
    FROM emails
) d
WHERE d.id = e.id AND (e.message_id IS NULL OR d.n > 1);

ALTER TABLE emails ALTER COLUMN message_id SET NOT NULL;
ALTER TABLE emails ADD CONSTRAINT emails_tenant_message_id_key UNIQUE (tenant_id, message_id);
ALTER TABLE emails DROP COLUMN sha256;

-- +goose Down

ALTER TABLE emails ADD COLUMN sha256 bytea;
UPDATE emails e SET sha256 = sha256(r.data) FROM email_raw r WHERE r.email_id = e.id;
ALTER TABLE emails ALTER COLUMN sha256 SET NOT NULL;
ALTER TABLE emails ADD CONSTRAINT emails_tenant_id_sha256_key UNIQUE (tenant_id, sha256);
ALTER TABLE emails DROP COLUMN message_id;
