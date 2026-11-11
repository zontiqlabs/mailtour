import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

/** A tour the tenant sells. Booking emails are matched to tours by name. */
model Tour {
  @visibility(Lifecycle.Read)
  id: uuid;

  /** Unique within the tenant, ignoring case. */
  @minLength(1)
  name: string;

  @visibility(Lifecycle.Read)
  createdAt: utcDateTime;
}

@route("/v1/tours")
@useAuth(TenantKey)
@tag("tours")
interface Tours {
  @summary("List tours")
  @get
  @operationId("listTours")
  list(): List<Tour> | Unauthorized;

  @summary("Create a tour")
  @post
  @operationId("createTour")
  create(@body tour: Create<Tour>): Created<Tour> | BadRequest | Unauthorized | Conflict;

  @summary("Get a tour")
  @get
  @operationId("getTour")
  get(@path tourId: uuid): Tour | Unauthorized | NotFound;

  /** Renaming is allowed: bookings refer to the tour by ID. */
  @summary("Change a tour")
  @patch
  @operationId("updateTour")
  update(@path tourId: uuid, @body tour: MergePatchUpdate<Tour>): Tour
    | BadRequest
    | Unauthorized
    | NotFound
    | Conflict;

  /** Not allowed while any booking refers to the tour (409). */
  @summary("Delete a tour")
  @delete
  @operationId("deleteTour")
  delete(@path tourId: uuid): NoContent | Unauthorized | NotFound | Conflict;
}
