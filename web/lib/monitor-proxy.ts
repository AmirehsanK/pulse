import type { ErrorResponse } from "./api";

const api = "http://127.0.0.1:8080";
const root = "/api/v1/monitors";
const item = /^\/api\/v1\/monitors\/[a-fA-F0-9]{8}(?:-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}(?:\/(checks|incidents|pause|resume))?$/;
const noStore = { "Cache-Control": "no-store" };

function error(status: number, message: string) {
  return Response.json({ error: message } satisfies ErrorResponse, { status, headers: noStore });
}

function validQuery(action: string | undefined, params: URLSearchParams) {
  for (const [key, value] of params) {
    if (action !== "checks" || params.getAll(key).length !== 1) return false;
    if (key !== "limit" && key !== "before") return false;
    if (!/^[1-9]\d{0,18}$/.test(value)) return false;
    if (BigInt(value) > (key === "limit" ? 100n : 9223372036854775807n)) return false;
  }
  return true;
}

export async function forwardMonitor(request: Request) {
  const { headers, method } = request;
  const { pathname, searchParams, port } = new URL(request.url);
  const collection = pathname === root;
  const match = item.exec(pathname);
  if (!collection && !match) return error(404, "Unknown monitor route");
  const action = match?.[1];
  const methods = collection ? ["GET", "POST"]
    : !action ? ["GET", "PATCH", "DELETE"]
    : action === "pause" || action === "resume" ? ["POST"] : ["GET"];
  if (!methods.includes(method)) return error(405, "Method not allowed");
  if (!validQuery(action, searchParams)) return error(400, "Invalid monitor query");

  // Next can use the listener address in request.url even for a localhost tab.
  // Never infer the public origin from forwarded headers.
  const host = headers.get("host");
  const suffix = port ? ":" + port : "";
  if (host !== "127.0.0.1" + suffix && host !== "localhost" + suffix) {
    return error(403, "Local requests only");
  }
  const site = headers.get("sec-fetch-site");
  if (method !== "GET" && (headers.get("origin") !== "http://" + host || (site && site !== "same-origin"))) {
    return error(403, "Same-origin writes only");
  }

  const config = method === "PATCH" || (collection && method === "POST");
  if (config && headers.get("content-type")?.split(";")[0]?.trim().toLowerCase() !== "application/json") {
    return error(415, "Expected JSON");
  }

  try {
    // Limit config input even when the browser omits Content-Length.
    let body: ArrayBuffer | undefined;
    if (config && request.body) {
      const buffer = new Uint8Array(16 * 1024);
      let offset = 0;
      for await (const chunk of request.body) {
        if (offset + chunk.length > buffer.length) return error(413, "Config exceeds 16 KiB");
        buffer.set(chunk, offset);
        offset += chunk.length;
      }
      body = buffer.buffer.slice(0, offset);
    }
    const target = new URL(api + pathname);
    target.search = searchParams.toString();
    const response = await fetch(target, {
      method, body,
      headers: config ? { "Content-Type": "application/json" } : {},
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(10_000)]),
      redirect: "error", cache: "no-store",
    });
    if (response.status === 204) return new Response(null, { status: 204, headers: noStore });
    if (response.status >= 300 && response.status < 400) return error(502, "Unexpected API redirect");
    const result = Response.json(await response.json(), { status: response.status, headers: noStore });
    const location = response.headers.get("location");
    const created = location && item.exec(location);
    if (response.status === 201 && created && !created[1]) {
      result.headers.set("Location", location);
    }
    return result;
  } catch {
    return error(502, "Pulse API unavailable");
  }
}
