import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

enum InboundEmailOutcome {
  /** Stored for the tenant whose inbound tag is in the recipient (202). */
  stored,

  /** The tenant already has an email with this `Message-ID`: nothing changed (200). */
  duplicate,

  /** The recipient has no tag, or no tenant has it: the email was dropped (200). */
  unknown_recipient,
}

/** What happened to a received email. */
model InboundEmailResult {
  result: InboundEmailOutcome;
}

@route("/v1/inbound-emails")
@useAuth(InboundEmailKey)
@tag("inbound")
interface InboundEmails {
  /**
   * Called by the mail receiver for every email sent to the shared inbound address, once per
   * recipient. The email goes to the tenant whose `inboundTag` is the `+<tag>` part of the
   * recipient's local part (case is ignored). The receiver passes the recipient as it is.
   * At most 10 MB, with a `Message-ID` header (400 without one).
   *
   * The topmost `Authentication-Results` header must be the mail receiver's
   * (`mx.cloudflare.net`): its SPF result tells who forwarded the email, and its DKIM results
   * whether a booking platform signed it. An email that fails these checks is still stored, as
   * `failed`.
   */
  @summary("Hand over a received email")
  @post
  @operationId("receiveInboundEmail")
  receive(
    @header contentType: "message/rfc822",

    /** The envelope recipient (SMTP `RCPT TO`). It determines the tenant. */
    @header("X-Envelope-To") envelopeTo: string,

    /** The envelope sender (SMTP `MAIL FROM`). Stored with the email. */
    @header("X-Envelope-From") envelopeFrom: string,

    @body email: bytes,
  ): Accepted<InboundEmailResult> | InboundEmailResult | BadRequest | Unauthorized | PayloadTooLarge;
}
