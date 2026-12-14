import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace Mailtour;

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

/** The person who booked. */
model Customer {
  name?: string;
  phone?: string;
  email?: string;
}

/**
 * A booking of a tour. Bookings are made and changed only by booking emails; this API reads them.
 * A cancellation sets `status` to `canceled`. Bookings are never deleted.
 */
model Booking {
  id: uuid;

  /** The booking platform: lowercase letters and digits only, such as `getyourguide`. */
  platform: string;

  /** The platform's booking reference. */
  reference: string;

  tourId: uuid;
  status: BookingStatus;

  /** When the tour starts. A booking date without a time is 00:00 in the tenant's time zone. */
  activityTime: utcDateTime;

  /** At least one ticket. */
  tickets: Tickets;

  customer?: Customer;
  pickupAddress?: string;
  createdAt: utcDateTime;

  /** When an email last changed the booking. Equal to `createdAt` until then. */
  updatedAt: utcDateTime;
}

/** The order of a booking list. */
enum BookingSort {
  /** By `activityTime`, earliest first. */
  activityTime,

  /** By `createdAt`, newest first. */
  createdAt,

  /** By `updatedAt`, newest first. */
  updatedAt,
}

enum BookingAction {
  create,
  update,
  cancel,
}

/**
 * One booking field an email changed. `field` is the field's path in `Booking`, such as
 * `activityTime`, `tickets.adults` or `customer.name`. `from` is absent if the field was not set
 * before, `to` if it is not set after.
 */
model FieldChange {
  field: string;
  from?: unknown;
  to?: unknown;
}

/** What one email did to a booking. */
model BookingChange {
  /** The email that made the change. */
  emailId: uuid;

  action: BookingAction;

  /** A short description of the email, written by the model that read it. */
  summary: string;

  /** The fields that changed. A `create` lists every field it set. */
  fields: FieldChange[];

  createdAt: utcDateTime;
}

@route("/v1/bookings")
@useAuth(TenantKey)
@tag("bookings")
interface Bookings {
  /**
   * Sorted by `sort`: `activityTime` earliest first, `createdAt` and `updatedAt` newest first; ties
   * by `id` in the same direction. Canceled bookings are included.
   */
  @summary("List bookings")
  @get
  @operationId("listBookings")
  list(
    ...PageParameters,

    /** The order of the list. A `cursor` works only with the `sort` it was returned for. */
    @query sort?: BookingSort = BookingSort.activityTime,

    /** Only bookings at or after this time. */
    @query activityFrom?: utcDateTime,

    /** Only bookings before this time. */
    @query activityTo?: utcDateTime,

    @query tourId?: uuid,

    /** Only bookings from this platform. */
    @query platform?: string,

    /** Only bookings with this platform reference. */
    @query reference?: string,

    /**
     * Only bookings created or changed at or after this time. To sync, pass the time your previous
     * sync started, minus a minute, and expect to see some bookings again.
     */
    @query updatedSince?: utcDateTime,
  ): Page<Booking> | BadRequest | Unauthorized;

  @summary("Get a booking")
  @get
  @operationId("getBooking")
  get(@path bookingId: uuid): Booking | Unauthorized | NotFound;

  /** Oldest first: how the emails made the booking what it is now. */
  @summary("List a booking's changes")
  @route("/{bookingId}/changes")
  @get
  @operationId("listBookingChanges")
  listChanges(@path bookingId: uuid): List<BookingChange> | Unauthorized | NotFound;
}
