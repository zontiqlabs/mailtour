import "@typespec/http";
import "./types.tsp";

using Http;

// Shared building blocks. They live outside the service namespace, so only what an operation
// uses ends up in the OpenAPI file.
namespace Shared;

using TourGarden;

/** The master key from the configuration. Manages tenants. */
model MasterKey {
  type: AuthType.http;
  scheme: "Bearer";
}

/** A tenant's API key. It determines the tenant: every request made with it acts on that tenant's data. */
model TenantKey {
  type: AuthType.http;
  scheme: "Bearer";
}

/**
 * The inbound email key from the configuration. Used by the mail receiver, only to hand over
 * received emails.
 */
model InboundEmailKey {
  type: AuthType.http;
  scheme: "Bearer";
}

/** An error response with problem details. */
model ProblemResponse<Status extends int32> {
  @statusCode _: Status;
  @header contentType: "application/problem+json";
  @body problem: Problem;
}

/** The request is invalid. */
@error
model BadRequest is ProblemResponse<400>;

/** The key is missing or not valid for this request. */
@error
model Unauthorized is ProblemResponse<401>;

/** The resource does not exist. */
@error
model NotFound is ProblemResponse<404>;

/** The request conflicts with the current state of the resource. */
@error
model Conflict is ProblemResponse<409>;

/** The request body is too large. */
@error
model PayloadTooLarge is ProblemResponse<413>;

/** The service cannot handle requests right now. */
@error
model ServiceUnavailable is ProblemResponse<503>;

/** A list that has no pages: every item is returned at once. */
@friendlyName("{name}List", T)
model List<T> {
  items: T[];
}

/** One page of a list. */
@friendlyName("{name}Page", T)
model Page<T> {
  items: T[];

  /** Pass as `cursor` to get the next page. Absent on the last page. */
  nextCursor?: string;
}

/** A successful request without a response body. */
model NoContent {
  @statusCode _: 204;
}

/** A resource was created. */
model Created<T> {
  @statusCode _: 201;
  @body body: T;
}

/** The request was accepted. */
model Accepted<T> {
  @statusCode _: 202;
  @body body: T;
}
