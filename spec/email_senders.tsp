import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

/**
 * An address the tenant forwards booking emails from. Incoming emails are assigned to a tenant by
 * their envelope sender.
 */
model EmailSender {
  @visibility(Lifecycle.Read)
  id: uuid;

  /** Stored lowercase with any `+tag` removed. Unique across all tenants. */
  @format("email")
  address: string;

  @visibility(Lifecycle.Read)
  createdAt: utcDateTime;
}

@route("/v1/email-senders")
@useAuth(TenantKey)
@tag("email-senders")
interface EmailSenders {
  @summary("List email senders")
  @get
  @operationId("listEmailSenders")
  list(): List<EmailSender> | Unauthorized;

  /** 409 if this or another tenant already has the address. */
  @summary("Add an email sender")
  @post
  @operationId("createEmailSender")
  create(@body sender: Create<EmailSender>): Created<EmailSender>
    | BadRequest
    | Unauthorized
    | Conflict;

  @summary("Remove an email sender")
  @delete
  @operationId("deleteEmailSender")
  delete(@path emailSenderId: uuid): NoContent | Unauthorized | NotFound;
}
