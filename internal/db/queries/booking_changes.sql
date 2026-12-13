-- name: InsertBookingChange :one
INSERT INTO booking_changes (id, tenant_id, booking_id, email_id, action, summary, fields)
VALUES (@id, @tenant_id, @booking_id, @email_id, @action, @summary, @fields)
RETURNING *;

-- Oldest first.
-- name: ListBookingChanges :many
SELECT * FROM booking_changes
WHERE tenant_id = @tenant_id AND booking_id = @booking_id
ORDER BY id;
