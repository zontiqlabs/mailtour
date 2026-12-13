# Mailtour

Mailtour turns booking emails into bookings. Tenants (organizations) forward the booking emails that platforms such as GetYourGuide, Viator and Airbnb send them; Mailtour reads each email and creates, changes or cancels the booking it describes. Bookings come only from emails. Other systems read bookings, their history and failed emails through the REST API; Mailtour sends nothing out on its own.

It runs as a Docker container next to PostgreSQL.

## Receiving emails

Each tenant forwards its booking emails automatically to one shared inbound address, with its `inboundTag` added after a `+`: `inbound+k7f3q6x2mz@<domain>`. The tag only says which tenant an email belongs to; it is not a secret.

The **mail receiver** in `mailreceiver/` is a Cloudflare Email Worker. It hands every email to `POST /v1/inbound-emails` and checks nothing itself. When the API is down, answers 5xx or rejects the inbound email key, the worker fails, so Cloudflare answers the sending server with a temporary error and that server retries later. Emails the API refuses for good (unknown tag, no `Message-ID`, larger than 10 MB) are rejected, so their sender gets a bounce.

The API stores every email it accepts, but only reads one that passes these checks, based on the `Authentication-Results` header that Cloudflare adds on top of the email:

- **Forwarded by an allowed sender.** SPF passed for the envelope sender, and that sender, without its `+…` part, is one of the tenant's allowed senders (`/v1/allowed-senders`, or **Senders** in the portal). Gmail, Google Workspace (`jane+caf_=…@gmail.com`) and Microsoft 365 (`jane+SRS=…@example.com`) forwarding are supported. Forwarders that rewrite the sender as `SRS0=…`, and forwarding by hand, are not.
- **Signed by the platform.** An email from GetYourGuide, Viator or Airbnb has a valid DKIM signature from that platform's domain.

An email that fails a check is stored as `failed` with the reason and never read. Emails are told apart by `Message-ID`: a second email with the same one is a duplicate and is dropped.

To set up a tenant: add the mailbox that will forward as an allowed sender, then turn on forwarding to the inbound address. The mail provider's confirmation email shows up among the tenant's failed emails (it is not from an allowed sender); open its raw email in the portal to confirm.

### Setting up the mail receiver

1. In Cloudflare, turn on Email Routing for the domain and, in its settings, subaddressing.
2. In `mailreceiver/`, run `npx wrangler deploy`, then set the worker's two secrets: `npx wrangler secret put API_URL` (the public HTTPS address of the API) and `npx wrangler secret put INBOUND_EMAIL_KEY`. They are kept in Cloudflare, not in the repository, and survive later deploys.
3. Add a routing rule from `inbound@<domain>` to the worker. Leave the catch-all off.

Test it locally with `npx wrangler dev` (with `API_URL` and `INBOUND_EMAIL_KEY` in `mailreceiver/.dev.vars`, which git ignores) and `curl -X POST 'http://localhost:8787/cdn-cgi/local/email' --url-query 'from=…' --url-query 'to=inbound+<tag>@…' --data-binary @email.eml`. Locally there is no `Authentication-Results`, so add one to the email to make it pass the checks. Run the worker's tests with `npm test --prefix mailreceiver`.

## Reading emails

A worker inside the server reads pending emails one at a time, in the order they were received. For each email it turns the body into short Markdown and asks Claude what the email does to which booking. It then applies that in one transaction, or marks the email `failed` with the reason. After a temporary error, such as the Claude API being unavailable, it waits (30 seconds, doubling up to 10 minutes) and tries the same email again, so emails about one booking are never applied out of order. Run a single instance: two would sometimes read the same email twice (it is applied once, but paid for twice).

## API

The contract is written in [TypeSpec](https://typespec.io) in `spec/` and compiled to OpenAPI 3.1 in `openapi/openapi.yaml`. The Go server code in `internal/api/` is generated from that file with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen).

Mailtour has three keys, all sent as `Authorization: Bearer <key>`:

- **admin key** (configuration): manages tenants;
- **tenant key** (returned when a tenant is created): manages that tenant's tours, allowed senders, bookings and emails;
- **inbound email key** (configuration): hands over received emails.

## Web portal

The server also serves a minimal web portal at `/`, a static page that uses the API. Choose **Admin** and enter the admin key to create, change and disable tenants and to replace their keys; choose **Tenant** and enter a tenant key to see that tenant's bookings (with the changes each email made), its emails (with the reason a failed one was not applied, and the raw email) and to manage its tours and allowed senders. The key is kept only in the browser tab (`sessionStorage`) and sent with each API request, so serve Mailtour over HTTPS in production.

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

## Releases

Pushing a version tag builds the Docker image and publishes it to GitHub Container Registry, with a GitHub release: `git tag v0.1.0 && git push origin v0.1.0` gives `ghcr.io/zontiqlabs/mailtour:0.1.0` and `:latest` (`.github/workflows/release.yml`).

## Test data

`testdata/emails/` holds booking emails used to test reading emails. They are based on real emails from GetYourGuide, Viator and Airbnb and have been anonymized: names, phone numbers, email and postal addresses of customers and staff, booking references and other IDs, and the tour operator's identity are replaced with made-up values; all dates are shifted; link addresses are removed; customer messages are reworded. A few emails in `testdata/emails/synthetic/` are made up entirely. Any resemblance to real people or bookings is unintended.

If you believe something in this data still identifies you, please open an issue and it will be removed.
