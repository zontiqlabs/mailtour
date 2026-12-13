// The mail receiver: a Cloudflare Email Worker that hands every received email to the TourGarden
// API (POST /v1/inbound-emails). It checks nothing itself: the API decides.
//
// A temporary problem (the API is down or answers 5xx, the key is wrong, a timeout) throws, so
// Cloudflare answers the sending server with a temporary SMTP error and it retries later. A
// permanent problem rejects the email (permanent SMTP error), so the sender gets a bounce.

// The API takes emails of at most 10 MB. (Not exported: Workers read every export as a handler.)
const MAX_SIZE = 10 << 20;

const TIMEOUT_MS = 30_000;

export default {
  async email(message, env) {
    if (!env.API_URL || !env.INBOUND_EMAIL_KEY) {
      // A setup mistake: keep the email for a retry once it is fixed.
      throw new Error("The secrets API_URL and INBOUND_EMAIL_KEY must be set.");
    }
    if (message.rawSize > MAX_SIZE) {
      message.setReject("The email is larger than 10 MB.");
      return;
    }
    const body = await new Response(message.raw).arrayBuffer();
    const res = await fetch(new URL("/v1/inbound-emails", env.API_URL), {
      method: "POST",
      headers: {
        "Authorization": `Bearer ${env.INBOUND_EMAIL_KEY}`,
        "Content-Type": "message/rfc822",
        "X-Envelope-To": message.to,
        "X-Envelope-From": message.from,
      },
      body,
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });

    if (res.status === 200 || res.status === 202) {
      const { result } = await res.json();
      if (result === "unknown_recipient") message.setReject("Unknown recipient.");
      return;
    }
    if (res.status === 400 || res.status === 413) {
      message.setReject(await problemDetail(res));
      return;
    }
    throw new Error(`TourGarden API answered ${res.status}: ${await problemDetail(res)}`);
  },
};

// problemDetail returns the detail of a problem+json answer, or its status text.
async function problemDetail(res) {
  try {
    const problem = await res.json();
    if (typeof problem.detail === "string" && problem.detail) return problem.detail;
  } catch {
    // not JSON
  }
  return res.statusText || `HTTP ${res.status}`;
}
