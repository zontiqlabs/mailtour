-- name: CreateBooking :one
INSERT INTO bookings (
    id, tenant_id, tour_id, status, activity_time,
    adults, children, infants, seniors,
    customer_name, customer_phone, customer_email, pickup_address,
    source_platform, source_reference
) VALUES (
    @id, @tenant_id, @tour_id, @status, @activity_time,
    @adults, @children, @infants, @seniors,
    @customer_name, @customer_phone, @customer_email, @pickup_address,
    @source_platform, @source_reference
)
RETURNING *;

-- name: GetBooking :one
SELECT * FROM bookings WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetBookingForUpdate :one
SELECT * FROM bookings WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- Sorted by activity_time, then id. The page starts after (after_time, after_id) when given.
-- name: ListBookings :many
SELECT * FROM bookings
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(activity_from)::timestamptz IS NULL OR activity_time >= sqlc.narg(activity_from))
  AND (sqlc.narg(activity_to)::timestamptz IS NULL OR activity_time < sqlc.narg(activity_to))
  AND (sqlc.narg(tour_id)::uuid IS NULL OR tour_id = sqlc.narg(tour_id))
  AND (sqlc.narg(platform)::text IS NULL OR source_platform = sqlc.narg(platform))
  AND (sqlc.narg(reference)::text IS NULL OR source_reference = sqlc.narg(reference))
  AND (sqlc.narg(after_time)::timestamptz IS NULL
       OR (activity_time, id) > (sqlc.narg(after_time), sqlc.narg(after_id)::uuid))
ORDER BY activity_time, id
LIMIT @row_limit;

-- name: UpdateBooking :one
UPDATE bookings SET
    tour_id = @tour_id,
    status = @status,
    activity_time = @activity_time,
    adults = @adults,
    children = @children,
    infants = @infants,
    seniors = @seniors,
    customer_name = @customer_name,
    customer_phone = @customer_phone,
    customer_email = @customer_email,
    pickup_address = @pickup_address
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DeleteBooking :execrows
DELETE FROM bookings WHERE tenant_id = @tenant_id AND id = @id;
