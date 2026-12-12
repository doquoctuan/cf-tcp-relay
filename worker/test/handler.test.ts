import { describe, expect, it } from "vitest";
import { handle, type Deps, type Env } from "../src/handler";
import type { Target } from "../src/target";
import { fakeSock, fakeWS, type FakeSock } from "./fakes";

const S32 = "s".repeat(32);
const ENV: Env = { SECRETS: S32, ALLOW: "api-online.futabus.vn:443" };

function req(query = "?host=api-online.futabus.vn&port=443", headers: Record<string, string> = {}, path = "/v1/connect") {
  return new Request("https://relay.test" + path + query, {
    headers: { Upgrade: "websocket", Authorization: "Bearer " + S32, ...headers },
  });
}

/** `makeSock` runs inside connect, so a rejected `opened` exists only once the handler awaits it. */
function deps(makeSock: () => FakeSock = () => fakeSock(), openTimeoutMs?: number) {
  const calls: Target[] = [];
  const state: { sock?: FakeSock } = {};
  const d: Deps = {
    connect(t) {
      calls.push(t);
      state.sock = makeSock();
      return state.sock;
    },
    pair: () => [fakeWS(), fakeWS()],
    upgrade: () => new Response(null, { status: 200, headers: { "x-upgraded": "1" } }),
    openTimeoutMs,
  };
  return { d, calls, state };
}

async function expectError(res: Response, status: number, code?: string) {
  expect(res.status).toBe(status);
  if (code) expect(await res.json()).toEqual({ error: code });
}

describe("handle", () => {
  it("refuses everything when SECRETS is empty", async () => {
    const { d, calls } = deps();
    await expectError(await handle(req(), { ...ENV, SECRETS: "short" }, d), 503, "relay_not_configured");
    expect(calls).toHaveLength(0);
  });

  it("refuses everything when ALLOW is empty", async () => {
    const { d } = deps();
    await expectError(await handle(req(), { ...ENV, ALLOW: "" }, d), 503, "relay_not_configured");
  });

  it("checks configuration before the path", async () => {
    const { d } = deps();
    await expectError(await handle(req("", {}, "/x"), {}, d), 503, "relay_not_configured");
  });

  it("returns 404 for another path", async () => {
    const { d } = deps();
    await expectError(await handle(req("", {}, "/x"), ENV, d), 404);
  });

  it("requires a websocket upgrade", async () => {
    const { d } = deps();
    await expectError(await handle(req(undefined, { Upgrade: "h2c" }), ENV, d), 426, "upgrade_required");
  });

  it("rejects a bad target before checking auth", async () => {
    const { d } = deps();
    await expectError(await handle(req("?host=a.com&port=0", { Authorization: "" }), ENV, d), 400, "bad_target");
  });

  it("rejects a wrong secret without connecting", async () => {
    const { d, calls } = deps();
    await expectError(await handle(req(undefined, { Authorization: "Bearer " + "x".repeat(32) }), ENV, d), 401, "unauthorized");
    expect(calls).toHaveLength(0);
  });

  it("rejects a target outside the allowlist without connecting", async () => {
    const { d, calls } = deps();
    await expectError(await handle(req("?host=evil.com&port=443"), ENV, d), 403, "forbidden_target");
    expect(calls).toHaveLength(0);
  });

  it("returns 502 and closes the socket when connect fails", async () => {
    const { d, state } = deps(() => fakeSock(Promise.reject(new Error("refused"))));
    await expectError(await handle(req(), ENV, d), 502, "connect_failed");
    expect(state.sock?.closed).toBe(1);
  });

  it("returns 502 when the socket never opens", async () => {
    const { d, state } = deps(() => fakeSock(new Promise(() => {})), 20);
    await expectError(await handle(req(), ENV, d), 502, "connect_failed");
    expect(state.sock?.closed).toBe(1);
  });

  it("connects to the normalized target and upgrades", async () => {
    const { d, calls } = deps();
    const res = await handle(req("?host=API-Online.futabus.vn.&port=443"), ENV, d);
    expect(res.headers.get("x-upgraded")).toBe("1");
    expect(calls).toEqual([{ host: "api-online.futabus.vn", port: 443 }]);
  });
});
