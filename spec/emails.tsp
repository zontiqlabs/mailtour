import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

enum EmailStatus {
  /** Waiting to be read. */
  pending,

  /**
   * Read, and every change it describes was applied. Emails that need no change, such as reviews,
   * newsletters or booking requests, are also `processed`.
   */
  processed,

  /** Could not be used, and no booking was changed. `failureReason` says why. */
  failed,
}

/**
 * A booking email the tenant forwarded. TourGarden reads each email once, oldest first, and
 * creates, changes or cancels the bookings it describes. A failed email is not read again and
 * changes nothing, so the booking it was about may be out of date: check failed emails.
 *
 * Emails that fail a check on receipt are stored as `failed` and never read: an email must be
 * forwarded by an allowed sender (see `listAllowedSenders`), and an email from a booking platform
 * must be signed (DKIM) by that platform. Other emails, such as a mail provider's forwarding
 * confirmation, are also stored as `failed`: open them with `downloadRawEmail`.
 */
model Email {
  id: uuid;
  receivedAt: utcDateTime;

  /** The `Message-ID` header. A tenant's emails have different Message-IDs. */
  messageId: string;

  /** The envelope sender (SMTP `MAIL FROM`). */
  envelopeFrom: string;

  /** The `From` header. Empty if missing. */
  from: string;

  /** The `Subject` header. Empty if missing. */
  subject: string;

  status: EmailStatus;

  /** Why the email could not be used. Present exactly when `status` is `failed`. */
  failureReason?: string;

  /** When the email was read. Absent while `pending`. */
  processedAt?: utcDateTime;
}

/** The email as received. */
model RawEmail {
  @header contentType: "message/rfc822";
  @body email: bytes;
}

@route("/v1/emails")
@useAuth(TenantKey)
@tag("emails")
interface Emails {
  /** Newest first. */
  @summary("List emails")
  @get
  @operationId("listEmails")
  list(
    ...PageParameters,

    /** Only emails with this status, such as `failed`. */
    @query status?: EmailStatus,
  ): Page<Email> | BadRequest | Unauthorized;

  @summary("Get an email")
  @get
  @operationId("getEmail")
  get(@path emailId: uuid): Email | Unauthorized | NotFound;

  @summary("Download the raw email")
  @route("/{emailId}/raw")
  @get
  @operationId("downloadRawEmail")
  downloadRaw(@path emailId: uuid): RawEmail | Unauthorized | NotFound;
}
