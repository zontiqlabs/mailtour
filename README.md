# TourGarden

TourGarden turns booking emails into bookings. Tenants (organizations) forward the booking emails that platforms such as GetYourGuide, Viator and Airbnb send them; TourGarden reads each email and creates, changes or cancels the booking it describes. Bookings come only from emails. Other systems read bookings, their history and failed emails through the REST API; TourGarden sends nothing out on its own.

It runs as a Docker container next to PostgreSQL.

## Reading emails

A worker inside the server reads pending emails one at a time, in the order they were received. For each email it turns the body into short Markdown and asks Claude what the email does to which booking. It then applies that in one transaction, or marks the email `failed` with the reason. After a temporary error, such as the Claude API being unavailable, it waits (30 seconds, doubling up to 10 minutes) and tries the same email again, so emails about one booking are never applied out of order. Run a single instance: two would sometimes read the same email twice (it is applied once, but paid for twice).

## API

The contract is written in [TypeSpec](https://typespec.io) in `spec/` and compiled to OpenAPI 3.1 in `openapi/openapi.yaml`. The Go server code in `internal/api/` is generated from that file with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen).

TourGarden has three keys, all sent as `Authorization: Bearer <key>`:

- **admin key** (configuration): manages tenants;
- **tenant key** (returned when a tenant is created): manages that tenant's tours, bookings and emails;
- **inbound email key** (configuration): hands over received emails.

## Web portal

The server also serves a minimal web portal at `/`, a static page that uses the API. Choose **Admin** and enter the admin key to create, change and disable tenants and to replace their keys; choose **Tenant** and enter a tenant key to see that tenant's bookings (with the changes each email made), its emails (with the reason a failed one was not applied, and the raw email) and to manage its tours. The key is kept only in the browser tab (`sessionStorage`) and sent with each API request, so serve TourGarden over HTTPS in production.

## Configuration

Environment variables:

| Variable            | Required | Description                                                       |
|---------------------|----------|-------------------------------------------------------------------|
| `DATABASE_URL`      | yes      | PostgreSQL connection string. Migrations run at startup.          |
| `ADMIN_KEY`         | yes      | The admin key, at least 32 characters.                            |
| `INBOUND_EMAIL_KEY` | yes      | The inbound email key, at least 32 characters, different from the admin key. |
| `LISTEN_ADDR`       | no       | HTTP listen address. Default `:8080`.                             |
| `ANTHROPIC_API_KEY` | yes      | Anthropic API key, used to read booking emails with Claude.       |
| `ANTHROPIC_MODEL`   | no       | Claude model that reads emails. Default `claude-opus-5-5`.        |

## Test data

`testdata/emails/` holds booking emails used to test reading emails. They are based on real emails from GetYourGuide, Viator and Airbnb and have been anonymized: names, phone numbers, email and postal addresses of customers and staff, booking references and other IDs, and the tour operator's identity are replaced with made-up values; all dates are shifted; link addresses are removed; customer messages are reworded. A few emails in `testdata/emails/synthetic/` are made up entirely. Any resemblance to real people or bookings is unintended.

If you believe something in this data still identifies you, please open an issue and it will be removed.
