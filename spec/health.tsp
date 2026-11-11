import "@typespec/http";
import "@typespec/openapi";
import "./common.tsp";

using Http;
using OpenAPI;
using Shared;

namespace TourGarden;

/** The service is up. */
model HealthStatus {
  status: "ok";
}

@route("/healthz")
@useAuth(NoAuth)
@tag("health")
interface Health {
  /** Needs no key. 503 while the service cannot reach its database. */
  @summary("Check health")
  @get
  @operationId("getHealth")
  get(): HealthStatus | ServiceUnavailable;
}
