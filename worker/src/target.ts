export type Target = { host: string; port: number };

/** Lowercases, strips IPv6 brackets and a trailing dot. */
export function normalizeHost(raw: string): string {
  let h = raw.trim().toLowerCase();
  if (h.startsWith("[") && h.endsWith("]")) h = h.slice(1, -1);
  if (h.endsWith(".")) h = h.slice(0, -1);
  return h;
}

/** Parses a port in 1..65535 written as plain decimal digits; null otherwise. */
export function parsePort(raw: string | null): number | null {
  if (!raw || !/^\d{1,5}$/.test(raw)) return null;
  const n = Number(raw);
  return n >= 1 && n <= 65535 ? n : null;
}

/** Reads ?host=&port= from a relay request URL. */
export function parseTarget(url: URL): Target | null {
  const raw = url.searchParams.get("host");
  const port = parsePort(url.searchParams.get("port"));
  if (raw === null || port === null) return null;
  const host = normalizeHost(raw);
  if (!host || /[\s/@?#]/.test(host)) return null;
  return { host, port };
}
