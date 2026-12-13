import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";

import worker from "./src/index.js";

const MAX_SIZE = 10 << 20;

const env = { API_URL: "https://api.example.com", INBOUND_EMAIL_KEY: "test-inbound-key" };
const RAW = "Message-ID: <a@b>\r\nSubject: hi\r\n\r\nbody\r\n";

function fakeMessage(raw = RAW, rawSize = raw.length) {
  return {
    from: "jane+caf_=bookings=x@gmail.com",
    to: "bookings+k7f3q6x2mz@example.com",
    raw: new Blob([raw]).stream(),
    rawSize,
    rejected: null,
    setReject(reason) { this.rejected = reason; },
  };
}

const json = (status, body) => new Response(JSON.stringify(body), {
  status, headers: { "Content-Type": status < 300 ? "application/json" : "application/problem+json" },
});

let realFetch;
let calls;
let answer;

beforeEach(() => {
  realFetch = globalThis.fetch;
  calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), init });
    return typeof answer === "function" ? answer() : answer;
  };
});

afterEach(() => { globalThis.fetch = realFetch; });

test("hands the email over with the envelope", async () => {
  answer = json(202, { result: "stored" });
  const m = fakeMessage();
  await worker.email(m, env);
  assert.equal(m.rejected, null);
  assert.equal(calls.length, 1);
  const { url, init } = calls[0];
  assert.equal(url, "https://api.example.com/v1/inbound-emails");
  assert.equal(init.method, "POST");
  assert.deepEqual(init.headers, {
    "Authorization": "Bearer test-inbound-key",
    "Content-Type": "message/rfc822",
    "X-Envelope-To": "bookings+k7f3q6x2mz@example.com",
    "X-Envelope-From": "jane+caf_=bookings=x@gmail.com",
  });
  assert.equal(new TextDecoder().decode(init.body), RAW);
  assert.ok(init.signal instanceof AbortSignal);
});

test("a duplicate is accepted", async () => {
  answer = json(200, { result: "duplicate" });
  const m = fakeMessage();
  await worker.email(m, env);
  assert.equal(m.rejected, null);
});

test("an unknown recipient is rejected", async () => {
  answer = json(200, { result: "unknown_recipient" });
  const m = fakeMessage();
  await worker.email(m, env);
  assert.equal(m.rejected, "Unknown recipient.");
});

for (const status of [400, 413]) {
  test(`${status} is rejected with the problem detail`, async () => {
    answer = json(status, { title: "Bad", status, detail: "The email has no Message-ID header." });
    const m = fakeMessage();
    await worker.email(m, env);
    assert.equal(m.rejected, "The email has no Message-ID header.");
  });
}

for (const status of [401, 500, 503]) {
  test(`${status} throws so the sender retries`, async () => {
    answer = () => new Response("oops", { status, statusText: "Nope" });
    const m = fakeMessage();
    await assert.rejects(worker.email(m, env), new RegExp(`answered ${status}: Nope`));
    assert.equal(m.rejected, null);
  });
}

test("a network error throws", async () => {
  answer = () => { throw new TypeError("fetch failed"); };
  const m = fakeMessage();
  await assert.rejects(worker.email(m, env), /fetch failed/);
  assert.equal(m.rejected, null);
});

test("a too large email is rejected without calling the API", async () => {
  const m = fakeMessage(RAW, MAX_SIZE + 1);
  await worker.email(m, env);
  assert.match(m.rejected, /larger than 10 MB/);
  assert.equal(calls.length, 0);
});

test("missing settings throw so the sender retries", async () => {
  for (const missing of ["API_URL", "INBOUND_EMAIL_KEY"]) {
    const m = fakeMessage();
    await assert.rejects(worker.email(m, { ...env, [missing]: "" }), /must be set/);
    assert.equal(m.rejected, null);
  }
  assert.equal(calls.length, 0);
});
