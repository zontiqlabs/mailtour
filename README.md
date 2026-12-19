# Mailtour

Mailtour turns booking emails into bookings.

Tour operators get an email from GetYourGuide, Viator or Airbnb for every new booking, change and cancellation. 
Mailtour reads these emails with LLM and keeps an up-to-date list of bookings, with the history of each one. 
Other systems read the bookings through a REST API, so they don't need an integration with every platform.

Mailtour plays well with [TourLatch](https://tourlatch.com).

## Supported platforms

| Platform     | Emails sent from                |
|--------------|---------------------------------|
| GetYourGuide | `getyourguide.com`              |
| Viator       | `viator.com`, `tripadvisor.com` |
| Airbnb       | `airbnb.com`                    |

New bookings, changes and cancellations update the bookings. Other emails from these platforms, such as messages, reviews and payouts, are kept but change nothing. Emails from other senders are not read.

## How it works

1. A tour operator (a *tenant*) sets up its mailbox once to **forward booking emails automatically** to its own Mailtour address, such as `inbound+k7f3q6x2mz@example.com`.
2. Mailtour checks that each email was forwarded by the tenant's mailbox and really comes from the platform, then creates, changes or cancels the booking it describes.
3. Other systems read the bookings through the API. In the web portal the tenant sees its bookings, its emails and why an email could not be used.

## Running Mailtour

Mailtour is a Docker image (`ghcr.io/zontiqlabs/mailtour`) that runs next to PostgreSQL; see `compose.yml`. It is configured with environment variables:

| Variable            | Required | Description                                                                         |
|---------------------|----------|-------------------------------------------------------------------------------------|
| `DATABASE_URL`      | yes      | PostgreSQL connection string. Migrations run at startup.                            |
| `ADMIN_KEY`         | yes      | The admin key, at least 32 characters.                                              |
| `INBOUND_EMAIL_KEY` | yes      | The key the mail receiver uses, at least 32 characters, different from the admin key. |
| `ANTHROPIC_API_KEY` | yes      | Anthropic API key, used to read emails with Claude.                                 |
| `ANTHROPIC_MODEL`   | no       | Claude model. Default `claude-opus-5-5`.                                            |
| `LISTEN_ADDR`       | no       | HTTP listen address. Default `:8080`.                                               |

## Setting up the mail receiver

Emails reach Mailtour through a Cloudflare Email Worker (`mailreceiver/`).

1. In Cloudflare, turn on Email Routing for the domain and, in its settings, subaddressing. Email Routing replaces the domain's MX records, so use a subdomain if the domain already receives mail.
2. In `mailreceiver/`, run `npx wrangler deploy`, then `npx wrangler secret put API_URL` (Mailtour's HTTPS address) and `npx wrangler secret put INBOUND_EMAIL_KEY`.
3. Add a routing rule from `inbound@<domain>` to the worker. Leave the catch-all off.

## Setting up a tenant

1. Open the portal (`https://<your Mailtour>/`), log in as **Admin** with the admin key and create the tenant. Note its tenant key and inbound address.
2. Log in as **Tenant** with the tenant key. Add the tenant's tours, and under **Senders** the mailbox that will forward.
3. In that mailbox (Gmail, Google Workspace or Microsoft 365), add the inbound address as a forwarding address. The provider's confirmation email shows up among the tenant's failed emails; open its raw email to confirm.
4. Turn on automatic forwarding, for all mail or with a filter for the platforms' emails.

## Technical details

- **API.** Written in [TypeSpec](https://typespec.io) (`spec/`), compiled to `openapi/openapi.yaml`. Keys are sent as `Authorization: Bearer <key>`: the admin key manages tenants, a tenant key manages that tenant's data, the inbound email key hands over received emails.
- **Checks on received emails.** Based on the `Authentication-Results` header Cloudflare adds: SPF must pass for a sender on the tenant's allowed list (its `+…` part ignored), and a platform's email must have a valid DKIM signature from that platform. An email that fails is stored as `failed` with the reason and never read. Emails with the same `Message-ID` are duplicates and are dropped. If Mailtour is down, the sending server retries later.
- **Reading emails.** Emails are read one at a time, in the order received. After a temporary error, such as LLM API being unavailable, the same email is retried with a growing delay.
- **Development.** `make generate` after changing the spec or queries, `make test` (needs Docker), `make lint`, and `npm test --prefix mailreceiver`. Run the worker locally with `npx wrangler dev`, using `mailreceiver/.dev.vars`.

## Test data

`testdata/emails/` holds booking emails used to test reading emails. 
They are based on real emails from GetYourGuide, Viator and Airbnb and have been anonymized: names, phone numbers, email and postal addresses of customers and staff, booking references and other IDs, and the tour operator's identity are replaced with made-up values; all dates are shifted; link addresses are removed; customer messages are reworded. 
A few emails in `testdata/emails/synthetic/` are made up entirely. 
Any resemblance to real people or bookings is unintended.

If you believe something in this data still identifies you, please open an issue and it will be removed.
