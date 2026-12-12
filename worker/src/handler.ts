import { isAllowed, parseAllow } from "./allow";
import { checkAuth, parseSecrets } from "./auth";
import { pipe } from "./pipe";
import { parseTarget, type Target } from "./target";

export type Env = { SECRETS?: string; ALLOW?: string };

export interface Sock {
  opened: Promise<unknown>;
  readable: ReadableStream<Uint8Array>;
  writable: WritableStream<Uint8Array>;
  close(): Promise<void>;
}

export interface WS {
  binaryType: string;
  accept(): void;
  send(data: ArrayBuffer | Uint8Array): void;
  close(code?: number, reason?: string): void;
  addEventListener(type: "message" | "close" | "error", fn: (ev: any) => void): void;
}

export type Deps = {
  connect(t: Target): Sock;
  pair(): [client: WS, server: WS];
  upgrade(client: WS): Response;
  /** How long to wait for the TCP connection to open (default 10 s). */
  openTimeoutMs?: number;
};

const PATH = "/v1/connect";

function fail(status: number, error: string): Response {
  return Response.json({ error }, { status });
}

async function opens(sock: Sock, ms: number): Promise<boolean> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<false>((resolve) => (timer = setTimeout(() => resolve(false), ms)));
  try {
    return await Promise.race([sock.opened.then(() => true), timeout]);
  } catch {
    return false;
  } finally {
    if (timer !== undefined) clearTimeout(timer);
  }
}

/** Implements protocol v1: checks the request, opens the TCP socket, then upgrades and relays. */
export async function handle(req: Request, env: Env, deps: Deps): Promise<Response> {
  const secrets = parseSecrets(env.SECRETS);
  const allow = parseAllow(env.ALLOW);
  if (secrets.length === 0 || allow.length === 0) return fail(503, "relay_not_configured");

  const url = new URL(req.url);
  if (url.pathname !== PATH) return fail(404, "not_found");
  if (req.headers.get("Upgrade")?.toLowerCase() !== "websocket") return fail(426, "upgrade_required");

  const target = parseTarget(url);
  if (!target) return fail(400, "bad_target");
  if (!(await checkAuth(req.headers.get("Authorization"), secrets))) return fail(401, "unauthorized");
  if (!isAllowed(allow, target)) return fail(403, "forbidden_target");

  let sock: Sock;
  try {
    sock = deps.connect(target);
  } catch {
    return fail(502, "connect_failed");
  }
  if (!(await opens(sock, deps.openTimeoutMs ?? 10_000))) {
    await sock.close().catch(() => {});
    return fail(502, "connect_failed");
  }

  const [client, server] = deps.pair();
  pipe(server, sock).catch(() => console.error("relay: unexpected pipe failure"));
  return deps.upgrade(client);
}
