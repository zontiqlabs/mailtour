import "@typespec/http";

using Http;

namespace TourGarden;

/** A UUID (version 7, so IDs sort by creation time). */
@format("uuid")
scalar uuid extends string;

/** An error, as RFC 9457 problem details. */
model Problem {
  /** A URI identifying the kind of problem. */
  type?: string = "about:blank";

  /** A short summary of the kind of problem. */
  title: string;

  /** The HTTP status code. */
  status: int32;

  /** What went wrong in this case. */
  detail?: string;
}

/** Paging parameters. */
model PageParameters {
  /** The maximum number of items to return. */
  @query
  @minValue(1)
  @maxValue(200)
  limit?: int32 = 50;

  /** The `nextCursor` of the previous page. */
  @query
  cursor?: string;
}
