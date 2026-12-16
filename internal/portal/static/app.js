// Mailtour portal: a client of the API. The admin logs in with the admin key and manages
// tenants; a tenant logs in with its key and sees its bookings, emails and tours. The key is kept
// in localStorage, so the user stays logged in on this device until they log out or the key stops
// working (a 401 logs them out).
//
// Everything that comes from the API is put on the page as text (textContent), never as HTML.
"use strict";

const app = document.getElementById("app");

// --- Session ----------------------------------------------------------------------------------

const ROLES = {
  tenant: { label: "Tenant", keyLabel: "Tenant key", check: "/v1/tenant",
    invalid: "The tenant key is not valid or the tenant is disabled." },
  admin: { label: "Admin", keyLabel: "Admin key", check: "/v1/tenants",
    invalid: "The admin key is not valid." },
};

const session = {
  get role() { return localStorage.getItem("role") === "admin" ? "admin" : "tenant"; },
  get key() { return localStorage.getItem("key"); },
  logIn(role, key) { localStorage.setItem("role", role); localStorage.setItem("key", key); },
  logOut() { localStorage.removeItem("key"); cache.tenant = null; },
};

// Per page load: the logged-in tenant.
const cache = { tenant: null };

// --- API --------------------------------------------------------------------------------------

class APIError extends Error {
  constructor(status, detail) {
    super(detail || `The request failed (${status}).`);
    this.status = status;
  }
}

// api calls the API with the session key. body is sent as JSON (as a merge patch for PATCH).
// A 401 ends the session.
async function api(method, path, body, { key = session.key, blob = false } = {}) {
  const headers = { Authorization: `Bearer ${key}` };
  const init = { method, headers };
  if (body !== undefined) {
    headers["Content-Type"] = method === "PATCH" ? "application/merge-patch+json" : "application/json";
    init.body = JSON.stringify(body);
  }
  const res = await fetch(path, init);
  if (!res.ok) {
    let detail = "";
    try { detail = (await res.json()).detail || ""; } catch { /* not problem details */ }
    throw new APIError(res.status, detail);
  }
  if (res.status === 204) return null;
  return blob ? res.blob() : res.json();
}

function query(params) {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
  const s = q.toString();
  return s ? `?${s}` : "";
}

// --- DOM helpers ------------------------------------------------------------------------------

// h creates an element. attrs are properties (onclick etc. included); children are nodes or
// strings (as text), nested arrays are flattened, null and undefined are skipped.
function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k in el) el[k] = v;
    else el.setAttribute(k, v);
  }
  el.append(...children.flat(Infinity).filter((c) => c !== null && c !== undefined && c !== false)
    .map((c) => (c instanceof Node ? c : String(c))));
  return el;
}

function table(headers, rows) {
  if (rows.length === 0) return h("p", null, "Nothing here.");
  return h("table", null,
    h("thead", null, h("tr", null, headers.map((t) => h("th", null, t)))),
    h("tbody", null, rows.map((cells) => h("tr", null, cells.map((c) => h("td", null, c))))));
}

// fieldsTable shows label/value pairs.
function fieldsTable(pairs) {
  return h("table", null, h("tbody", null,
    pairs.map(([label, value]) => h("tr", null, h("th", null, label), h("td", null, value ?? "")))));
}

function link(hash, text) { return h("a", { href: hash }, text); }

// twoStep is a button that acts on the second click, so nothing is changed by one stray click.
function twoStep(label, confirmLabel, action) {
  let armed = false;
  let timer;
  const btn = h("button", { type: "button" }, label);
  btn.addEventListener("click", async () => {
    if (!armed) {
      armed = true;
      btn.textContent = confirmLabel;
      timer = setTimeout(() => { armed = false; btn.textContent = label; }, 5000);
      return;
    }
    clearTimeout(timer);
    btn.disabled = true;
    await action();
    btn.disabled = false;
    armed = false;
    btn.textContent = label;
  });
  return btn;
}

const timeFormats = new Map();

// fmtTime shows an RFC 3339 time as "2027-10-21 09:45" in the given zone (the browser's when
// undefined).
function fmtTime(iso, timeZone) {
  if (!iso) return "";
  const k = timeZone || "";
  if (!timeFormats.has(k)) {
    timeFormats.set(k, new Intl.DateTimeFormat("sv-SE", {
      timeZone, year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23",
    }));
  }
  return timeFormats.get(k).format(new Date(iso));
}

function fmtTickets(t) {
  const names = [["adults", "adult"], ["children", "child"], ["infants", "infant"], ["seniors", "senior"]];
  const parts = names.filter(([k]) => t[k]).map(([k, one]) => `${t[k]} ${t[k] === 1 ? one : k}`);
  return parts.join(", ") || "none";
}

// --- Page frame -------------------------------------------------------------------------------

let page; // { error, notice, content } elements of the current page

// frame renders the header and empty slots for the current page.
function frame(nav) {
  const error = h("p", { className: "error", hidden: true });
  const notice = h("div", { className: "notice", hidden: true });
  const content = h("div", null, "Loading…");
  app.replaceChildren(
    h("header", null,
      h("h1", null, "Mailtour"),
      h("nav", null, nav, h("button", { type: "button", onclick: logOut }, "Log out"))),
    error, notice, content);
  page = { error, notice, content };
  return page;
}

function showError(err) {
  if (err instanceof APIError && err.status === 401) {
    session.logOut();
    renderLogin("Your key is no longer valid. Log in again.");
    return;
  }
  page.error.textContent = err.message;
  page.error.hidden = false;
}

// clearMessages hides the error and notice before a view renders again.
function clearMessages() {
  page.error.hidden = true;
  page.notice.hidden = true;
}

function showNotice(...children) {
  page.notice.replaceChildren(...children);
  page.notice.hidden = false;
}

function logOut() {
  session.logOut();
  location.hash = "";
  renderLogin();
}

// --- Login ------------------------------------------------------------------------------------

function renderLogin(message) {
  const label = h("span", null, ROLES[session.role].keyLabel);
  const key = h("input", { type: "password", required: true, autocomplete: "off", size: 50 });
  const error = h("p", { className: "error", hidden: !message }, message || "");
  const radios = Object.entries(ROLES).map(([role, r]) => h("label", null,
    h("input", {
      type: "radio", name: "role", value: role, checked: role === session.role,
      onchange: () => { label.textContent = r.keyLabel; },
    }), ` ${r.label} `));

  const form = h("form", null,
    h("fieldset", null, h("legend", null, "I am"), radios),
    h("p", null, h("label", null, label, h("br"), key)),
    h("button", null, "Log in"));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const role = form.elements.role.value;
    error.hidden = true;
    try {
      await api("GET", ROLES[role].check, undefined, { key: key.value });
    } catch (err) {
      error.textContent = err.status === 401 ? ROLES[role].invalid : err.message;
      error.hidden = false;
      return;
    }
    session.logIn(role, key.value);
    if (location.hash) route(); else location.hash = "#/";
  });
  app.replaceChildren(h("h1", null, "Mailtour"), error, form);
  key.focus();
}

// --- Routing ----------------------------------------------------------------------------------

// route renders the page for the current hash: "#/path?query".
async function route() {
  if (!session.key) {
    renderLogin();
    return;
  }
  const [path, q] = location.hash.replace(/^#/, "").split("?");
  const params = new URLSearchParams(q || "");
  const parts = (path || "/").split("/").filter(Boolean);
  page = null;
  try {
    if (session.role === "admin") {
      frame(link("#/", "Tenants"));
      await adminTenants();
      return;
    }
    if (!cache.tenant) cache.tenant = await api("GET", "/v1/tenant");
    frame([link("#/bookings", "Bookings"), link("#/emails", "Emails"), link("#/tours", "Tours"),
      link("#/senders", "Senders")]);
    const t = cache.tenant;
    app.querySelector("header").append(h("p", null,
      h("strong", null, t.name), ` · ${t.timeZone} · forward booking emails to the inbound address with `,
      h("code", null, `+${t.inboundTag}`), " added before the @"));
    const [section, id] = parts;
    if (section === "emails" && id) await tenantEmail(id);
    else if (section === "emails") await tenantEmails(params);
    else if (section === "bookings" && id) await tenantBooking(id);
    else if (section === "tours") await tenantTours();
    else if (section === "senders") await tenantSenders();
    else await tenantBookings(params);
  } catch (err) {
    if (!page) frame([]);
    page.content.replaceChildren();
    showError(err);
  }
}

window.addEventListener("hashchange", route);
route();

// --- Admin: tenants ---------------------------------------------------------------------------

function showKey(tenant, key) {
  showNotice(
    h("p", null, `Tenant key of ${tenant.name}: `, h("code", null, key)),
    h("p", null, h("strong", null, "Copy it now: it is not shown again."),
      " Inbound tag: ", h("code", null, tenant.inboundTag)));
}

let timeZones;
function timeZoneList() {
  if (!timeZones) {
    timeZones = h("datalist", { id: "time-zones" },
      (Intl.supportedValuesOf ? Intl.supportedValuesOf("timeZone") : []).map((z) => h("option", { value: z })));
  }
  return timeZones;
}

function tenantForm(tenant, submitLabel, onSubmit) {
  const name = h("input", { required: true, value: tenant ? tenant.name : "" });
  const timeZone = h("input", {
    required: true, value: tenant ? tenant.timeZone : "", placeholder: "Europe/Helsinki",
  });
  timeZone.setAttribute("list", "time-zones");
  const disabled = h("input", { type: "checkbox", checked: tenant ? tenant.disabled : false });
  const form = h("form", null,
    h("label", null, "Name ", name), " ",
    h("label", null, "Time zone ", timeZone), " ",
    tenant ? [h("label", null, disabled, " Disabled"), " "] : null,
    h("button", null, submitLabel));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await onSubmit({ name: name.value.trim(), timeZone: timeZone.value.trim(), disabled: disabled.checked });
  });
  return form;
}

async function adminTenants() {
  const { items } = await api("GET", "/v1/tenants");
  clearMessages();
  const create = tenantForm(null, "Create tenant", async ({ name, timeZone }) => {
    try {
      const res = await api("POST", "/v1/tenants", { name, timeZone });
      await adminTenants();
      showKey(res.tenant, res.key);
    } catch (err) { showError(err); }
  });

  const rows = items.map((t) => {
    const actions = h("span");
    const edit = h("button", { type: "button" }, "Edit");
    edit.addEventListener("click", () => {
      actions.replaceChildren(tenantForm(t, "Save", async (v) => {
        const patch = {};
        for (const k of ["name", "timeZone", "disabled"]) if (v[k] !== t[k]) patch[k] = v[k];
        try {
          if (Object.keys(patch).length) await api("PATCH", `/v1/tenants/${t.id}`, patch);
          await adminTenants();
        } catch (err) { showError(err); }
      }), h("button", { type: "button", onclick: () => adminTenants().catch(showError) }, "Cancel"));
    });
    const rotate = twoStep("New key", "Really replace? The old key stops working", async () => {
      try {
        const res = await api("POST", `/v1/tenants/${t.id}/rotate-key`);
        showKey(t, res.key);
      } catch (err) { showError(err); }
    });
    actions.append(edit, " ", rotate);
    return [t.name, t.timeZone, h("code", null, t.inboundTag), t.disabled ? "yes" : "no", fmtTime(t.createdAt), actions];
  });

  page.content.replaceChildren(
    timeZoneList(),
    h("h2", null, "Tenants"),
    table(["Name", "Time zone", "Inbound tag", "Disabled", "Created", ""], rows),
    h("h2", null, "New tenant"),
    create);
}

// --- Tenant: bookings -------------------------------------------------------------------------

function pager(params, nextCursor) {
  const links = [];
  if (params.get("cursor")) {
    const first = new URLSearchParams(params);
    first.delete("cursor");
    links.push(link(`${location.hash.split("?")[0]}${query(Object.fromEntries(first))}`, "First page"));
  }
  if (nextCursor) {
    const next = new URLSearchParams(params);
    next.set("cursor", nextCursor);
    links.push(link(`${location.hash.split("?")[0]}?${next}`, "Next page"));
  }
  return h("nav", null, links);
}

async function tourNames() {
  const { items } = await api("GET", "/v1/tours");
  return { tours: items, name: new Map(items.map((t) => [t.id, t.name])) };
}

async function tenantBookings(params) {
  const tz = cache.tenant.timeZone;
  const [{ tours, name }, page_] = await Promise.all([
    tourNames(),
    api("GET", `/v1/bookings${query({
      reference: params.get("reference"), tourId: params.get("tour"), sort: params.get("sort"),
      cursor: params.get("cursor"),
    })}`),
  ]);

  const reference = h("input", { value: params.get("reference") || "" });
  const tour = h("select", null, h("option", { value: "" }, "All tours"),
    tours.map((t) => h("option", { value: t.id, selected: t.id === params.get("tour") }, t.name)));
  const sort = h("select", null, [
    ["", "Activity time (earliest first)"], ["createdAt", "Created (newest first)"],
    ["updatedAt", "Updated (newest first)"],
  ].map(([value, label]) => h("option", { value, selected: value === (params.get("sort") || "") }, label)));
  const filter = h("form", null,
    h("label", null, "Reference ", reference), " ", h("label", null, "Tour ", tour), " ",
    h("label", null, "Sort ", sort), " ", h("button", null, "Filter"));
  filter.addEventListener("submit", (e) => {
    e.preventDefault();
    location.hash = `#/bookings${query({ reference: reference.value.trim(), tour: tour.value, sort: sort.value })}`;
  });

  const rows = page_.items.map((b) => [
    fmtTime(b.activityTime, tz), name.get(b.tourId) || b.tourId, b.platform,
    link(`#/bookings/${encodeURIComponent(b.id)}`, b.reference), b.status, fmtTickets(b.tickets),
    b.customer?.name || "", fmtTime(b.createdAt, tz), fmtTime(b.updatedAt, tz),
  ]);
  page.content.replaceChildren(
    h("h2", null, "Bookings"), filter,
    table(["Activity time", "Tour", "Platform", "Reference", "Status", "Tickets", "Customer", "Created", "Updated"], rows),
    pager(params, page_.nextCursor));
}

function fmtValue(field, value, tz, tourName) {
  if (value === undefined || value === null) return "—";
  if (field === "activityTime") return fmtTime(value, tz);
  if (field === "tourId") return tourName.get(value) || value;
  return typeof value === "string" ? value : JSON.stringify(value);
}

async function tenantBooking(id) {
  const tz = cache.tenant.timeZone;
  const path = `/v1/bookings/${encodeURIComponent(id)}`;
  const [b, changes, { name }] = await Promise.all([api("GET", path), api("GET", `${path}/changes`), tourNames()]);
  const c = b.customer || {};
  const rows = changes.items.map((ch) => [
    fmtTime(ch.createdAt, tz), ch.action, ch.summary,
    h("ul", null, ch.fields.map((f) => h("li", null, `${f.field}: `,
      "from" in f ? `${fmtValue(f.field, f.from, tz, name)} → ` : "", fmtValue(f.field, f.to, tz, name)))),
    link(`#/emails/${encodeURIComponent(ch.emailId)}`, "Email"),
  ]);
  page.content.replaceChildren(
    h("h2", null, `Booking ${b.reference}`),
    fieldsTable([
      ["Platform", b.platform], ["Reference", b.reference], ["Status", b.status],
      ["Tour", name.get(b.tourId) || b.tourId], ["Activity time", fmtTime(b.activityTime, tz)],
      ["Tickets", fmtTickets(b.tickets)], ["Customer", c.name], ["Phone", c.phone], ["Email", c.email],
      ["Pickup address", b.pickupAddress], ["Created", fmtTime(b.createdAt, tz)], ["Updated", fmtTime(b.updatedAt, tz)],
    ]),
    h("h3", null, "Changes"),
    table(["Time", "Action", "Summary", "Fields", ""], rows));
}

// --- Tenant: emails ---------------------------------------------------------------------------

async function tenantEmails(params) {
  const tz = cache.tenant.timeZone;
  const status = params.get("status") || "";
  const res = await api("GET", `/v1/emails${query({ status, cursor: params.get("cursor") })}`);

  const select = h("select", null, ["", "pending", "processed", "failed"].map((s) =>
    h("option", { value: s, selected: s === status }, s || "All")));
  const filter = h("form", null, h("label", null, "Status ", select), " ", h("button", null, "Filter"));
  filter.addEventListener("submit", (e) => {
    e.preventDefault();
    location.hash = `#/emails${query({ status: select.value })}`;
  });

  const rows = res.items.map((m) => [
    fmtTime(m.receivedAt, tz), m.from, link(`#/emails/${encodeURIComponent(m.id)}`, m.subject || "(no subject)"),
    m.status, m.failureReason || "",
  ]);
  page.content.replaceChildren(
    h("h2", null, "Emails"), filter,
    table(["Received", "From", "Subject", "Status", "Failure reason"], rows),
    pager(params, res.nextCursor));
}

async function tenantEmail(id) {
  const tz = cache.tenant.timeZone;
  const path = `/v1/emails/${encodeURIComponent(id)}`;
  const m = await api("GET", path);
  const download = h("button", { type: "button" }, "Download raw email");
  download.addEventListener("click", async () => {
    try {
      const blob = await api("GET", `${path}/raw`, undefined, { blob: true });
      const url = URL.createObjectURL(blob);
      const a = h("a", { href: url, download: `${m.id}.eml` });
      document.body.append(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (err) { showError(err); }
  });
  page.content.replaceChildren(
    h("h2", null, m.subject || "(no subject)"),
    fieldsTable([
      ["Received", fmtTime(m.receivedAt, tz)], ["Message-ID", m.messageId], ["Envelope from", m.envelopeFrom],
      ["From", m.from],
      ["Subject", m.subject], ["Status", m.status], ["Failure reason", m.failureReason],
      ["Processed", fmtTime(m.processedAt, tz)],
    ]),
    h("p", null, download));
}

// --- Tenant: tours ----------------------------------------------------------------------------

async function tenantTours() {
  const { items } = await api("GET", "/v1/tours");
  clearMessages();
  const tz = cache.tenant.timeZone;

  const rows = items.map((t) => {
    const nameCell = h("span", null, t.name);
    const actions = h("span");
    const rename = h("button", { type: "button" }, "Rename");
    rename.addEventListener("click", () => {
      const input = h("input", { required: true, value: t.name });
      const form = h("form", null, input, " ", h("button", null, "Save"), " ",
        h("button", { type: "button", onclick: () => tenantTours().catch(showError) }, "Cancel"));
      form.addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await api("PATCH", `/v1/tours/${t.id}`, { name: input.value.trim() });
          await tenantTours();
        } catch (err) { showError(err); }
      });
      nameCell.replaceChildren(form);
      input.focus();
    });
    const del = twoStep("Delete", "Really delete?", async () => {
      try {
        await api("DELETE", `/v1/tours/${t.id}`);
        await tenantTours();
      } catch (err) { showError(err); }
    });
    actions.append(rename, " ", del);
    return [nameCell, h("code", null, t.id), fmtTime(t.createdAt, tz), actions];
  });

  const name = h("input", { required: true });
  const create = h("form", null, h("label", null, "Name ", name), " ", h("button", null, "Create tour"));
  create.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await api("POST", "/v1/tours", { name: name.value.trim() });
      await tenantTours();
    } catch (err) { showError(err); }
  });

  page.content.replaceChildren(
    h("h2", null, "Tours"),
    h("p", null, "Mailtour matches booking emails to these names."),
    table(["Name", "ID", "Created", ""], rows),
    h("h2", null, "New tour"),
    create);
}

// --- Tenant: allowed senders ------------------------------------------------------------------

async function tenantSenders() {
  const { items } = await api("GET", "/v1/allowed-senders");
  clearMessages();
  const tz = cache.tenant.timeZone;

  const rows = items.map((a) => [a.email, fmtTime(a.createdAt, tz),
    twoStep("Remove", "Really remove?", async () => {
      try {
        await api("DELETE", `/v1/allowed-senders/${a.id}`);
        await tenantSenders();
      } catch (err) { showError(err); }
    })]);

  const email = h("input", { type: "email", required: true });
  const add = h("form", null, h("label", null, "Mailbox ", email), " ", h("button", null, "Add sender"));
  add.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await api("POST", "/v1/allowed-senders", { email: email.value.trim() });
      await tenantSenders();
    } catch (err) { showError(err); }
  });

  page.content.replaceChildren(
    h("h2", null, "Allowed senders"),
    h("p", null, "Only emails forwarded by these mailboxes are read; others are stored as failed. ",
      "Add the mailbox that forwards booking emails before turning on forwarding. ",
      "Gmail, Google Workspace and Microsoft 365 forwarding are supported."),
    table(["Mailbox", "Added", ""], rows),
    h("h2", null, "New sender"),
    add);
}
