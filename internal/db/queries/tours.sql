-- name: CreateTour :one
INSERT INTO tours (id, tenant_id, name)
VALUES (@id, @tenant_id, @name)
RETURNING *;

-- name: ListTours :many
SELECT * FROM tours WHERE tenant_id = @tenant_id ORDER BY id;

-- name: GetTour :one
SELECT * FROM tours WHERE tenant_id = @tenant_id AND id = @id;

-- name: TourExists :one
SELECT EXISTS (SELECT 1 FROM tours WHERE tenant_id = @tenant_id AND id = @id);

-- name: UpdateTour :one
UPDATE tours SET name = @name
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DeleteTour :execrows
DELETE FROM tours WHERE tenant_id = @tenant_id AND id = @id;
