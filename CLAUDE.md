# TourGarden

The API is spec-first.

1. Change the contract in `spec/*.tsp`.
2. Run `make generate`: it compiles `openapi/openapi.yaml`, lints it, and regenerates `internal/api/oapi.gen.go`.
3. Implement the change against the generated `StrictServerInterface`, then test.

Never edit `openapi/openapi.yaml` or `*.gen.go` by hand: they are overwritten.

Spec conventions:

- routes under `/v1` (except `/healthz`), camelCase fields, `operationId` = verb + resource;
- every operation has a `@summary` and lists the errors it can return (`Shared` models in `spec/common.tsp`);
- errors are RFC 9457 problem details (`application/problem+json`);
- `PATCH` is a JSON Merge Patch (`MergePatchUpdate<T>`);
- only emails and bookings are paged (`...PageParameters`, `Page<T>`); other lists return everything (`List<T>`);
- helpers live in the `Shared` namespace so only what operations use is emitted; models that should appear under their own name live in `namespace TourGarden`.
