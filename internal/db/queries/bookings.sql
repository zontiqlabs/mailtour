-- name: CreateBooking :one
INSERT INTO bookings (
    id, tenant_id, tour_id, status, activity_time,
    adults, children, infants, seniors,
    customer_name, customer_phone, customer_email, pickup_address,
    platform, reference
) VALUES (
    @id, @tenant_id, @tour_id, @status, @activity_time,
    @adults, @children, @infants, @seniors,
    @customer_name, @customer_phone, @customer_email, @pickup_address,
    @platform, @reference
)
RETURNING *;

-- name: GetBooking :one
SELECT * FROM bookings WHERE tenant_id = @tenant_id AND id = @id;

-- Sorted by activity_time, then id. The page starts after (after_time, after_id) when given.
-- name: ListBookings :many
SELECT * FROM bookings
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(activity_from)::timestamptz IS NULL OR activity_time >= sqlc.narg(activity_from))
  AND (sqlc.narg(activity_to)::timestamptz IS NULL OR activity_time < sqlc.narg(activity_to))
  AND (sqlc.narg(tour_id)::uuid IS NULL OR tour_id = sqlc.narg(tour_id))
  AND (sqlc.narg(platform)::text IS NULL OR platform = sqlc.narg(platform))
  AND (sqlc.narg(reference)::text IS NULL OR reference = sqlc.narg(reference))
  AND (sqlc.narg(updated_since)::timestamptz IS NULL OR updated_at >= sqlc.narg(updated_since))
  AND (sqlc.narg(after_time)::timestamptz IS NULL
       OR (activity_time, id) > (sqlc.narg(after_time), sqlc.narg(after_id)::uuid))
ORDER BY activity_time, id
LIMIT @row_limit;

-- ListBookings sorted by created_at, then id, newest first. The page starts after (before_time,
-- before_id) when given.
-- name: ListBookingsByCreated :many
SELECT * FROM bookings
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(activity_from)::timestamptz IS NULL OR activity_time >= sqlc.narg(activity_from))
  AND (sqlc.narg(activity_to)::timestamptz IS NULL OR activity_time < sqlc.narg(activity_to))
  AND (sqlc.narg(tour_id)::uuid IS NULL OR tour_id = sqlc.narg(tour_id))
  AND (sqlc.narg(platform)::text IS NULL OR platform = sqlc.narg(platform))
  AND (sqlc.narg(reference)::text IS NULL OR reference = sqlc.narg(reference))
  AND (sqlc.narg(updated_since)::timestamptz IS NULL OR updated_at >= sqlc.narg(updated_since))
  AND (sqlc.narg(before_time)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(before_time), sqlc.narg(before_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- ListBookings sorted by updated_at, then id, newest first. The page starts after (before_time,
-- before_id) when given.
-- name: ListBookingsByUpdated :many
SELECT * FROM bookings
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(activity_from)::timestamptz IS NULL OR activity_time >= sqlc.narg(activity_from))
  AND (sqlc.narg(activity_to)::timestamptz IS NULL OR activity_time < sqlc.narg(activity_to))
  AND (sqlc.narg(tour_id)::uuid IS NULL OR tour_id = sqlc.narg(tour_id))
  AND (sqlc.narg(platform)::text IS NULL OR platform = sqlc.narg(platform))
  AND (sqlc.narg(reference)::text IS NULL OR reference = sqlc.narg(reference))
  AND (sqlc.narg(updated_since)::timestamptz IS NULL OR updated_at >= sqlc.narg(updated_since))
  AND (sqlc.narg(before_time)::timestamptz IS NULL
       OR (updated_at, id) < (sqlc.narg(before_time), sqlc.narg(before_id)::uuid))
ORDER BY updated_at DESC, id DESC
LIMIT @row_limit;

-- name: GetBookingByReference :one
SELECT * FROM bookings
WHERE tenant_id = @tenant_id AND platform = @platform AND reference = @reference
FOR UPDATE;

-- Active bookings of a platform for one tour at one time: the candidates for an email without a
-- booking reference.
-- name: FindActiveBookings :many
SELECT * FROM bookings
WHERE tenant_id = @tenant_id AND platform = @platform AND tour_id = @tour_id
  AND activity_time = @activity_time AND status = 'active'
ORDER BY id
LIMIT 50
FOR UPDATE;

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
    pickup_address = @pickup_address,
    updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;
