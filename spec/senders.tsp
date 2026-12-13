import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

/**
 * A mailbox allowed to forward emails to the tenant's inbound address. An email is read only if
 * SPF passed for its envelope sender and that sender, without a `+…` part, is an allowed sender:
 * Gmail sends forwarded mail as `jane+caf_=…@gmail.com`, Microsoft 365 as `jane+SRS=…@example.com`.
 * Add the mailboxes before turning on forwarding: emails from other senders are stored as `failed`.
 */
model AllowedSender {
  @visibility(Lifecycle.Read)
  id: uuid;

  /**
   * A mailbox address such as `jane@example.com`, without a display name or a `+` part. Stored
   * in lower case; unique within the tenant.
   */
  @minLength(3)
  email: string;

  @visibility(Lifecycle.Read)
  createdAt: utcDateTime;
}

@route("/v1/allowed-senders")
@useAuth(TenantKey)
@tag("senders")
interface AllowedSenders {
  @summary("List allowed senders")
  @get
  @operationId("listAllowedSenders")
  list(): List<AllowedSender> | Unauthorized;

  @summary("Add an allowed sender")
  @post
  @operationId("createAllowedSender")
  create(@body sender: Create<AllowedSender>): Created<AllowedSender>
    | BadRequest
    | Unauthorized
    | Conflict;

  @summary("Remove an allowed sender")
  @delete
  @operationId("deleteAllowedSender")
  delete(@path allowedSenderId: uuid): NoContent | Unauthorized | NotFound;
}
