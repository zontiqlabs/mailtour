import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";
import "./common.tsp";
import "./tenants.tsp";
import "./tours.tsp";
import "./bookings.tsp";
import "./emails.tsp";
import "./inbound.tsp";
import "./senders.tsp";

using Http;
using OpenAPI;

/**
 * TourGarden turns booking emails into bookings. It stores a tenant's tours and the bookings
 * read from the booking emails that platforms send and the tenant forwards to TourGarden: to the
 * shared inbound address, tagged with the tenant's `inboundTag`. Bookings come only from emails.
 *
 * There are three kinds of keys, all sent as `Authorization: Bearer <key>`:
 *
 * - the **admin key** (from the configuration) manages tenants;
 * - a **tenant key** (returned when a tenant is created) manages that tenant's data;
 * - the **inbound email key** (from the configuration) is used by the mail receiver, only to hand
 *   over received emails.
 *
 * IDs are UUIDs (version 7, so they sort by creation time). Times are RFC 3339.
 */
@service(#{ title: "TourGarden API" })
@info(#{ version: "0.1.0" })
@tagMetadata("tenants", #{ description: "Organizations using TourGarden" })
@tagMetadata("tours", #{ description: "Tours the tenant sells" })
@tagMetadata("bookings", #{ description: "Bookings of the tenant's tours" })
@tagMetadata("emails", #{ description: "Booking emails the tenant forwarded" })
@tagMetadata("inbound", #{ description: "Handing over received emails" })
@tagMetadata("senders", #{ description: "Mailboxes allowed to forward emails" })
namespace TourGarden;
