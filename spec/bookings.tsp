import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

enum BookingStatus {
  active,
  canceled,
}

/** Ticket counts by category. Other categories in booking emails count as adults. */
model Tickets {
  @minValue(0) adults: int32;
  @minValue(0) children: int32;
  @minValue(0) infants: int32;
  @minValue(0) seniors: int32;
}

/** Ticket counts for a new booking. A missing category is 0. At least one ticket is required. */
model TicketsInput {
  @minValue(0) adults?: int32 = 0;
  @minValue(0) children?: int32 = 0;
  @minValue(0) infants?: int32 = 0;
  @minValue(0) seniors?: int32 = 0;
}

/** The person who booked. */
model Customer {
  name?: string;
  phone?: string;
  email?: string;
}

/** Where a booking came from. */
model BookingSource {
  /** The booking platform: lowercase letters and digits only, such as `getyourguide`. */
  platform: string;

  /** The platform's booking reference. */
  reference: string;
}

/**
 * A booking of a tour. Bookings made from emails carry a `source` and can only be changed by
 * further emails. Bookings without a `source` were made through this API and can be changed here.
 */
model Booking {
  @visibility(Lifecycle.Read)
  id: uuid;

  tourId: uuid;

  /** A canceled booking can be made active again. */
  @visibility(Lifecycle.Read, Lifecycle.Update)
  status: BookingStatus;

  /** When the tour starts. A booking date without a time is 00:00 in the tenant's time zone. */
  activityTime: utcDateTime;

  /** At least one ticket. */
  tickets: Tickets;

  customer?: Customer;
  pickupAddress?: string;

  /** Absent for bookings made through this API. */
  @visibility(Lifecycle.Read)
  source?: BookingSource;

  @visibility(Lifecycle.Read)
  createdAt: utcDateTime;
}

/** A booking made through this API. */
model NewBooking {
  tourId: uuid;
  activityTime: utcDateTime;
  tickets: TicketsInput;
  customer?: Customer;
  pickupAddress?: string;
}

@route("/v1/bookings")
@useAuth(TenantKey)
@tag("bookings")
interface Bookings {
  /** Sorted by `activityTime`, earliest first. Canceled bookings are included. */
  @summary("List bookings")
  @get
  @operationId("listBookings")
  list(
    ...PageParameters,

    /** Only bookings at or after this time. */
    @query activityFrom?: utcDateTime,

    /** Only bookings before this time. */
    @query activityTo?: utcDateTime,

    @query tourId?: uuid,

    /** Only bookings from this platform. */
    @query platform?: string,

    /** Only bookings with this platform reference. */
    @query reference?: string,
  ): Page<Booking> | BadRequest | Unauthorized;

  /** 400 if the tour does not exist. */
  @summary("Create a booking")
  @post
  @operationId("createBooking")
  create(@body booking: NewBooking): Created<Booking> | BadRequest | Unauthorized;

  @summary("Get a booking")
  @get
  @operationId("getBooking")
  get(@path bookingId: uuid): Booking | Unauthorized | NotFound;

  /**
   * Cancel by setting `status` to `canceled`. `null` clears an optional field. 409 for bookings made
   * from emails.
   */
  @summary("Change a booking")
  @patch
  @operationId("updateBooking")
  update(@path bookingId: uuid, @body booking: MergePatchUpdate<Booking>): Booking
    | BadRequest
    | Unauthorized
    | NotFound
    | Conflict;

  /** Removes the booking for good. 409 for bookings made from emails. */
  @summary("Delete a booking")
  @delete
  @operationId("deleteBooking")
  delete(@path bookingId: uuid): NoContent | Unauthorized | NotFound | Conflict;
}
