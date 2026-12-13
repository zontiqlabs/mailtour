import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

/** An organization whose tours and bookings TourGarden stores. */
model Tenant {
  @visibility(Lifecycle.Read)
  id: uuid;

  @minLength(1)
  name: string;

  /** An IANA time zone, such as `Europe/Lisbon`. Booking dates without a time are read as 00:00 in this zone. */
  timeZone: string;

  /**
   * Routes the tenant's forwarded emails. The tenant forwards to the shared inbound address
   * with `+<inboundTag>` added to its local part, e.g. `bookings+k7f3q6x2mz@…`. Generated when
   * the tenant is created; it cannot be changed. It is not a secret: only emails forwarded by
   * the tenant's allowed senders are read.
   */
  @visibility(Lifecycle.Read)
  @pattern("^[a-z2-7]{10}$")
  inboundTag: string;

  /** A disabled tenant's key is refused, and its incoming emails are stored as `failed`. */
  @visibility(Lifecycle.Read, Lifecycle.Update)
  disabled: boolean;

  @visibility(Lifecycle.Read)
  createdAt: utcDateTime;
}

/** A new tenant and its key. */
model NewTenant {
  tenant: Tenant;

  /** The tenant's key. It is returned only here: TourGarden stores a hash of it. */
  key: string;
}

/** A tenant's new key. */
model NewTenantKey {
  /** The tenant's key. It is returned only here: TourGarden stores a hash of it. */
  key: string;
}

@route("/v1/tenants")
@useAuth(AdminKey)
@tag("tenants")
interface Tenants {
  @summary("List tenants")
  @get
  @operationId("listTenants")
  list(): List<Tenant> | Unauthorized;

  @summary("Create a tenant")
  @post
  @operationId("createTenant")
  create(@body tenant: Create<Tenant>): Created<NewTenant> | BadRequest | Unauthorized;

  @summary("Get a tenant")
  @get
  @operationId("getTenant")
  get(@path tenantId: uuid): Tenant | Unauthorized | NotFound;

  /** Tenants are never deleted: set `disabled` instead. */
  @summary("Change a tenant")
  @patch
  @operationId("updateTenant")
  update(@path tenantId: uuid, @body tenant: MergePatchUpdate<Tenant>): Tenant
    | BadRequest
    | Unauthorized
    | NotFound;

  /** The old key stops working at once. */
  @summary("Replace a tenant's key")
  @route("/{tenantId}/rotate-key")
  @post
  @operationId("rotateTenantKey")
  rotateKey(@path tenantId: uuid): NewTenantKey | Unauthorized | NotFound;
}

@route("/v1/tenant")
@useAuth(TenantKey)
@tag("tenants")
interface CurrentTenant {
  @summary("Get the key's tenant")
  @get
  @operationId("getCurrentTenant")
  get(): Tenant | Unauthorized;
}
