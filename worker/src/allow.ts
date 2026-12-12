import { normalizeHost, parsePort, type Target } from "./target";

export type AllowEntry = { host: string; port: number; wildcard: boolean };

export function isIPLiteral(host: string): boolean {
  return host.includes(":") || /^\d{1,3}(\.\d{1,3}){3}$/.test(host);
}

/** Parses "host:port, *.domain:port, [::1]:22"; malformed entries are skipped. */
export function parseAllow(raw: string | undefined): AllowEntry[] {
  const out: AllowEntry[] = [];
  for (const item of (raw ?? "").split(",")) {
    const s = item.trim();
    const i = s.lastIndexOf(":");
    if (i <= 0) continue;
    const port = parsePort(s.slice(i + 1));
    if (port === null) continue;
    let host = normalizeHost(s.slice(0, i));
    const wildcard = host.startsWith("*.");
    if (wildcard) host = host.slice(2);
    if (!host || host.includes("*")) continue;
    out.push({ host, port, wildcard });
  }
  return out;
}

export function isAllowed(list: AllowEntry[], t: Target): boolean {
  return list.some((e) => {
    if (e.port !== t.port) return false;
    if (!e.wildcard) return e.host === t.host;
    return !isIPLiteral(t.host) && t.host.endsWith("." + e.host);
  });
}
