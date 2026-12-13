# TourGarden

The API is spec-first.

1. Change the contract in `spec/*.tsp`.
2. Run `make generate`: it compiles `openapi/openapi.yaml`, lints it, and regenerates `internal/api/oapi.gen.go`.
3. Implement the change against the generated `StrictServerInterface`, then test.

Never edit `openapi/openapi.yaml` or `*.gen.go` by hand: they are overwritten.

Database changes:

1. Add a new goose migration in `internal/db/migrations/` (never edit one that has shipped).
2. Add or change queries in `internal/db/queries/*.sql`.
3. Run `make generate` (sqlc runs as part of it), then use the generated methods on `db.Queries`.

Implementation conventions:

- tenant-owned queries always take `tenant_id`, taken only from `tenantFrom(ctx)`, never from the request;
- handlers return errors with `badRequest`/`notFound`/`conflict` (`internal/api/problem.go`), only with statuses their operation declares; any other error becomes a 500 that hides details;
- HTTP runs on chi (oapi-codegen `chi-server`); auth and request validation against the contract run before handlers, in oapi-codegen's nethttp-middleware validator configured in `internal/api/auth.go`; request logging and panic recovery use `go-chi/httplog`;
- the mail receiver (`mailreceiver/`) is a Cloudflare Email Worker in plain JS, with no dependencies and no build step, tested with `npm test --prefix mailreceiver` (`node --test`): it only hands emails to the API and checks nothing itself. The API checks each email on receipt (`internal/inbound/checks.go`) against the topmost `Authentication-Results` header, which Cloudflare adds;
- the web portal (`internal/portal`) is static HTML and plain JS, a client of the API with the user's key: no server-side logic, no build step, API text set with `textContent` only;
- tests are integration tests against PostgreSQL (testcontainers): `make test` needs Docker.

CI (`.github/workflows/ci.yml`) runs the tests with `-race`, fails if `make generate` or `go mod tidy` change anything, and runs golangci-lint (`.golangci.yml`; locally `make lint`).

Test emails: `testdata/emails/<platform>/` holds real emails, anonymized only: customer names and contacts, references and IDs, staff names and per-message tokens (Message-ID, Return-Path) replaced with fake values, every URL replaced with `https://<host>/redacted`, routing headers (Received, DKIM, Delivered-To, …) removed. Never add an email that is not anonymized; originals go in `not-anonymized-yet/` (gitignored) until they are. Each email needs its expected Markdown in `internal/emailtext/testdata/<platform>/`: create it with `go test ./internal/emailtext -update` and review it. It also needs its expected booking actions in `internal/extract/testdata/<platform>/<name>.json`, written by hand; `EXTRACT_LIVE=1 go test ./internal/extract -run TestModel` checks them against the real model (paid; needs `ANTHROPIC_API_KEY`).

Spec conventions:

- routes under `/v1`, camelCase fields, `operationId` = verb + resource;
- every operation has a `@summary` and lists the errors it can return (`Shared` models in `spec/common.tsp`);
- errors are RFC 9457 problem details (`application/problem+json`);
- `PATCH` is a JSON Merge Patch (`MergePatchUpdate<T>`);
- only emails and bookings are paged (`...PageParameters`, `Page<T>`); other lists return everything (`List<T>`);
- helpers live in the `Shared` namespace so only what operations use is emitted; models that should appear under their own name live in `namespace TourGarden`.
