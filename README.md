# TourGarden

TourGarden is a place where tour bookings live. It stores tours and bookings for many tenants (organizations). Bookings are created by hand through the REST API, or from booking emails that platforms send and tenants forward to TourGarden. Other systems read and change bookings through the API; TourGarden sends nothing out on its own.

It runs as a Docker container next to PostgreSQL.

## API

The contract is written in [TypeSpec](https://typespec.io) in `spec/` and compiled to OpenAPI 3.1 in `openapi/openapi.yaml`. The Go server code in `internal/api/` is generated from that file with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen).

Keys, all sent as `Authorization: Bearer <key>`:

- **master key** (configuration): manages tenants;
- **tenant key** (returned when a tenant is created): manages that tenant's tours, bookings and emails;
- **inbound email key** (configuration): hands over received emails.

## Development

Needs Node.js and Go.

```sh
npm --prefix spec install
make spec       # compile and lint the contract
make generate   # also regenerate the Go server code
```
