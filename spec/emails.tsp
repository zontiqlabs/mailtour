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

  /** Read. Any booking it describes has been saved. */
  processed,

  /** Could not be used: not a booking email TourGarden understands, or the tenant was disabled. */
  failed,
}

/**
 * A booking email the tenant forwarded. TourGarden reads it and creates, changes or cancels the
 * booking it describes. A booking is rebuilt from all of its emails in the order they were received.
 * Other emails, such as a mail provider's forwarding confirmation, are stored as `failed`: open
 * them with `downloadRawEmail`.
 */
model Email {
  id: uuid;
  receivedAt: utcDateTime;

  /** The envelope sender (SMTP `MAIL FROM`). */
  envelopeFrom: string;

  /** The `From` header. Empty if missing. */
  from: string;

  /** The `Subject` header. Empty if missing. */
  subject: string;

  status: EmailStatus;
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
  list(...PageParameters): Page<Email> | BadRequest | Unauthorized;

  @summary("Get an email")
  @get
  @operationId("getEmail")
  get(@path emailId: uuid): Email | Unauthorized | NotFound;

  @summary("Download the raw email")
  @route("/{emailId}/raw")
  @get
  @operationId("downloadRawEmail")
  downloadRaw(@path emailId: uuid): RawEmail | Unauthorized | NotFound;

  /**
   * Sets a processed or failed email back to `pending` so it is read again. 409 if it is already
   * pending.
   */
  @summary("Read an email again")
  @route("/{emailId}/retry")
  @post
  @operationId("retryEmail")
  retry(@path emailId: uuid): Email | Unauthorized | NotFound | Conflict;
}
