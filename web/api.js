export async function request(path, {
  method = "GET", token, body, form, signal, timeoutMs = 10000, responseType = "json"
} = {}) {
  const headers = {};
  if (token) headers.Authorization = "Bearer " + token;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const timeout = AbortSignal.timeout(timeoutMs);
  const response = await fetch(path, {
    method, headers, cache: "no-store",
    body: form ?? (body === undefined ? undefined : JSON.stringify(body)),
    signal: signal ? AbortSignal.any([signal, timeout]) : timeout
  });
  if (response.ok && responseType === "blob") return response.blob();
  const data = (response.headers.get("content-type") || "").includes("application/json")
    ? await response.json() : null;
  if (!response.ok) {
    throw Object.assign(new Error(data?.error || "Ошибка запроса · HTTP " + response.status), {
      status: response.status, code: data?.code
    });
  }
  return data;
}

export function messagePage(chatID, { before = "", query = "", send = request, ...options } = {}) {
  const params = new URLSearchParams({ limit: "30" });
  if (before) params.set("before", before);
  if (query) params.set("q", query);
  return send("/chats/" + encodeURIComponent(chatID) + "/messages?" + params, options);
}

export function newID() {
  if (crypto.randomUUID) return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 15) | 64;
  bytes[8] = (bytes[8] & 63) | 128;
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join("-");
}
