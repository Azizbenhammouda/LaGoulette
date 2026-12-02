// Every call goes through the API gateway (proxied by nginx in Docker, by Vite in dev):
//   /api/...       -> Port-Management   (REST)
//   /graphql/...   -> Port-Analytics    (GraphQL)
//   /soap/ws       -> Douane            (SOAP)
//   /workflow/...  -> Orchestrator      (workflows, SSE, gRPC telemetry bridge)

async function http(method, path, body) {
  const init = { method, headers: {} };
  if (body !== undefined) {
    init.headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(body);
  }
  const response = await fetch(path, init);
  const text = await response.text();
  if (!response.ok) {
    const detail = text.trim();
    throw new Error(detail ? `${detail} (HTTP ${response.status})` : `Request failed (HTTP ${response.status})`);
  }
  if (!text) return null;
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

/* ---------- REST: Port-Management ---------- */
export const rest = {
  vessels: () => http("GET", "/api/vessels"),
  vesselsInPort: () => http("GET", "/api/vessels/in-port"),
  createVessel: (input) => http("POST", "/api/vessels", input),
  updateVessel: (id, input) => http("PATCH", `/api/vessels/${id}`, input),
  deleteVessel: (id) => http("DELETE", `/api/vessels/${id}`),

  berths: () => http("GET", "/api/berths"),
  createBerth: (input) => http("POST", "/api/berths", input),
  deleteBerth: (id) => http("DELETE", `/api/berths/${id}`),
  reserveBerth: (name) => http("POST", "/api/berth-reservations", { name }),
  releaseBerth: (id) => http("DELETE", `/api/berth-reservations/${id}`),

  containers: (query = {}) => {
    const params = new URLSearchParams(Object.entries(query).filter(([, v]) => v));
    const suffix = params.toString() ? `?${params}` : "";
    return http("GET", `/api/containers${suffix}`);
  },
  createContainer: (input) => http("POST", "/api/containers", input),
  changeContainerStatus: (id, status) => http("PATCH", `/api/containers/${id}/status`, { status }),
  deleteContainer: (id) => http("DELETE", `/api/containers/${id}`),

  trucks: () => http("GET", "/api/truck-appointments"),
  createTruck: (input) => http("POST", "/api/truck-appointments", input),
  changeTruckStatus: (id, status) => http("PATCH", `/api/truck-appointments/${id}/status`, { status }),
  deleteTruck: (id) => http("DELETE", `/api/truck-appointments/${id}`),
};

/* ---------- GraphQL: Port-Analytics ---------- */
export async function graphql(query, variables = {}) {
  const result = await http("POST", "/graphql/query", { query, variables });
  if (result?.errors?.length) throw new Error(result.errors.map((e) => e.message).join("; "));
  return result.data;
}

/* ---------- SOAP: Douane ---------- */
const DOUANE_NS = "https://smartport.example.com/douane";

function escapeXML(value) {
  return String(value ?? "").replace(/[<>&'"]/g, (c) => ({
    "<": "&lt;", ">": "&gt;", "&": "&amp;", "'": "&apos;", '"': "&quot;",
  })[c]);
}

function recordToObject(element) {
  if (!element) return null;
  const result = {};
  for (const child of element.children) result[child.localName] = child.textContent;
  return result;
}

export async function soap(operation, fields) {
  const body = Object.entries(fields)
    .map(([name, value]) => `<d:${name}>${escapeXML(value)}</d:${name}>`)
    .join("");
  const envelope =
    `<?xml version="1.0" encoding="UTF-8"?>` +
    `<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/" xmlns:d="${DOUANE_NS}">` +
    `<soapenv:Header/><soapenv:Body><d:${operation}Request>${body}</d:${operation}Request></soapenv:Body>` +
    `</soapenv:Envelope>`;
  const response = await fetch("/soap/ws", {
    method: "POST",
    headers: { "Content-Type": "text/xml; charset=utf-8", SOAPAction: '""' },
    body: envelope,
  });
  const text = await response.text();
  const xml = new DOMParser().parseFromString(text, "text/xml");
  const fault = xml.getElementsByTagNameNS("*", "Fault")[0];
  if (fault) {
    const reason = fault.getElementsByTagName("faultstring")[0]?.textContent || "SOAP fault";
    throw new Error(reason);
  }
  if (!response.ok) throw new Error(`SOAP request failed (HTTP ${response.status})`);
  const root = xml.getElementsByTagNameNS(DOUANE_NS, `${operation}Response`)[0];
  if (!root) throw new Error("Unexpected SOAP response");
  const result = { raw: text, declarations: [] };
  for (const child of root.children) {
    if (child.localName === "declaration") result.declarations.push(recordToObject(child));
    else if (child.localName === "vessel") result.vessel = recordToObject(child);
    else result[child.localName] = child.textContent;
  }
  return result;
}

/* ---------- Orchestrator ---------- */
export const workflow = {
  config: () => http("GET", "/workflow/api/config"),
  list: () => http("GET", "/workflow/api/workflows"),
  telemetry: (assetId) => http("GET", `/workflow/api/vessels/${encodeURIComponent(assetId)}/telemetry`),
  graphVessel: (id) => http("GET", `/workflow/api/graphql/vessels/${encodeURIComponent(id)}`),
  registerProfile: (profile) => http("POST", "/workflow/api/vessel-profiles", profile),
  events: () => new EventSource("/workflow/api/events"),
};

/* ---------- formatting helpers ---------- */
export function formatDate(value) {
  const date = new Date(value);
  if (!value || Number.isNaN(date.getTime()) || date.getFullYear() < 1971) return "—";
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(date);
}

export function formatTime(value) {
  const date = new Date(value);
  if (!value || Number.isNaN(date.getTime()) || date.getFullYear() < 1971) return "—";
  return new Intl.DateTimeFormat(undefined, { timeStyle: "medium" }).format(date);
}

export function distanceKm(lat1, lon1, lat2, lon2) {
  const rad = (v) => (v * Math.PI) / 180;
  const dLat = rad(lat2 - lat1);
  const dLon = rad(lon2 - lon1);
  const a = Math.sin(dLat / 2) ** 2 + Math.cos(rad(lat1)) * Math.cos(rad(lat2)) * Math.sin(dLon / 2) ** 2;
  return 6371 * 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a));
}
