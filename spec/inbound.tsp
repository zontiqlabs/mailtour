import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

enum InboundEmailOutcome {
  /** Stored for the tenant that owns the envelope sender (202). */
  stored,

  /** Already received: nothing changed (200). */
  duplicate,

  /** No tenant has the envelope sender: the email was dropped (200). */
  unknown_sender,
}

/** What happened to a received email. */
model InboundEmailResult {
  result: InboundEmailOutcome;
}

@route("/v1/inbound-emails")
@useAuth(InboundKey)
@tag("inbound")
interface InboundEmails {
  /**
   * Called by the mail receiver for every email sent to the shared inbound address. The receiver
   * is expected to have checked the sender (SPF). At most 10 MB.
   */
  @summary("Hand over a received email")
  @post
  @operationId("receiveInboundEmail")
  receive(
    @header contentType: "message/rfc822",

    /** The envelope sender (SMTP `MAIL FROM`). */
    @header("X-Envelope-From") envelopeFrom: string,

    @body email: bytes,
  ): Accepted<InboundEmailResult> | InboundEmailResult | BadRequest | Unauthorized | PayloadTooLarge;
}
