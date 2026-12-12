import { describe, expect, it } from "vitest";
import { parseTarget } from "../src/target";

const u = (q: string) => new URL("https://relay.test/v1/connect" + q);

describe("parseTarget", () => {
  it("lowercases the host and strips a trailing dot", () => {
    expect(parseTarget(u("?host=API-Online.futabus.vn.&port=443"))).toEqual({ host: "api-online.futabus.vn", port: 443 });
  });

  it.each(["0", "65536", "44a", "-1", "1.5"])("rejects port %s", (p) => {
    expect(parseTarget(u(`?host=a.com&port=${p}`))).toBeNull();
  });

  it("rejects a missing port or host", () => {
    expect(parseTarget(u("?host=a.com"))).toBeNull();
    expect(parseTarget(u("?port=443"))).toBeNull();
  });

  it.each(["", "a/b", "u@h", "a b", "."])("rejects host %j", (h) => {
    expect(parseTarget(u(`?host=${encodeURIComponent(h)}&port=443`))).toBeNull();
  });
});
