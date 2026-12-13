# TourGarden

TourGarden is a place where tour bookings live. It stores tours and bookings for many tenants (organizations). Bookings are created by hand through the REST API, or from booking emails that platforms send and tenants forward to TourGarden. Other systems read and change bookings through the API; TourGarden sends nothing out on its own.

It runs as a Docker container next to PostgreSQL.

## API

The contract is written in [TypeSpec](https://typespec.io) in `spec/` and compiled to OpenAPI 3.1 in `openapi/openapi.yaml`. The Go server code in `internal/api/` is generated from that file with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen).

Keys, all sent as `Authorization: Bearer <key>`:

- **master key** (configuration): manages tenants;
- **tenant key** (returned when a tenant is created): manages that tenant's tours, bookings and emails;
- **inbound email key** (configuration): hands over received emails.

## Configuration

Environment variables:

| Variable            | Required | Description                                                       |
|---------------------|----------|-------------------------------------------------------------------|
| `DATABASE_URL`      | yes      | PostgreSQL connection string. Migrations run at startup.          |
| `MASTER_KEY`        | yes      | The master key, at least 32 characters.                           |
| `INBOUND_EMAIL_KEY` | yes      | The inbound email key, at least 32 characters, different from the master key. |
| `LISTEN_ADDR`       | no       | HTTP listen address. Default `:8080`.                             |

## Test data

`testdata/emails/` holds booking emails used to test reading emails. They are based on real emails from GetYourGuide, Viator and Airbnb and have been anonymized: names, phone numbers, email and postal addresses of customers and staff, booking references and other IDs, and the tour operator's identity are replaced with made-up values; all dates are shifted; link addresses are removed; customer messages are reworded. A few emails in `testdata/emails/synthetic/` are made up entirely. Any resemblance to real people or bookings is unintended.

If you believe something in this data still identifies you, please open an issue and it will be removed.
