import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";
import "./common.tsp";
import "./health.tsp";
import "./tenants.tsp";
import "./tours.tsp";
import "./bookings.tsp";
import "./emails.tsp";
import "./inbound.tsp";

using Http;
using OpenAPI;

/**
 * TourGarden is a place where tour bookings live. It stores a tenant's tours and bookings.
 * Bookings are created by hand through this API or from booking emails that platforms send
 * and the tenant forwards to TourGarden: to the shared inbound address, tagged with the tenant's
 * `inboundTag`.
 *
 * There are three kinds of keys, all sent as `Authorization: Bearer <key>`:
 *
 * - the **master key** (from the configuration) manages tenants;
 * - a **tenant key** (returned when a tenant is created) manages that tenant's data;
 * - the **inbound email key** (from the configuration) is used by the mail receiver, only to hand
 *   over received emails.
 *
 * IDs are UUIDs (version 7, so they sort by creation time). Times are RFC 3339.
 */
@service(#{ title: "TourGarden API" })
@info(#{ version: "0.1.0" })
@tagMetadata("health", #{ description: "Service health" })
@tagMetadata("tenants", #{ description: "Organizations using TourGarden" })
@tagMetadata("tours", #{ description: "Tours the tenant sells" })
@tagMetadata("bookings", #{ description: "Bookings of the tenant's tours" })
@tagMetadata("emails", #{ description: "Booking emails the tenant forwarded" })
@tagMetadata("inbound", #{ description: "Handing over received emails" })
namespace TourGarden;
