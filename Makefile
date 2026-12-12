.PHONY: spec generate build test

# Compile spec/*.tsp to openapi/openapi.yaml and lint it.
spec:
	npm --prefix spec run spec
	npm --prefix spec run lint

# Regenerate the Go code: the server from the OpenAPI file, the queries with sqlc.
generate: spec
	go generate ./...

build:
	go build ./...

# Integration tests start PostgreSQL with testcontainers: Docker must be running.
test:
	go test ./...
