.PHONY: spec generate

# Compile spec/*.tsp to openapi/openapi.yaml and lint it.
spec:
	npm run spec
	npm run lint

# Regenerate the Go server code from the OpenAPI file.
generate: spec
	go generate ./...
