import { describe, expect, it } from "vitest";
import { isAllowed, isIPLiteral, parseAllow } from "../src/allow";

const list = parseAllow("api-online.futabus.vn:443, *.example.com:443, 10.0.0.1:22, bad, *.x.com:*, [::1]:8080");

describe("parseAllow", () => {
  it("drops malformed entries", () => {
    expect(list).toHaveLength(4);
  });

  it("returns an empty list for missing or empty input", () => {
    expect(parseAllow(undefined)).toEqual([]);
    expect(parseAllow("")).toEqual([]);
    expect(parseAllow(" , ")).toEqual([]);
  });

  it("normalizes case and a trailing dot", () => {
    expect(isAllowed(parseAllow("API.Example.com.:443"), { host: "api.example.com", port: 443 })).toBe(true);
  });
});

describe("isAllowed", () => {
  it("matches an exact host and port", () => {
    expect(isAllowed(list, { host: "api-online.futabus.vn", port: 443 })).toBe(true);
    expect(isAllowed(list, { host: "api-online.futabus.vn", port: 80 })).toBe(false);
    expect(isAllowed(list, { host: "futabus.vn", port: 443 })).toBe(false);
  });

  it("matches wildcard subdomains at any depth but not the apex", () => {
    expect(isAllowed(list, { host: "a.example.com", port: 443 })).toBe(true);
    expect(isAllowed(list, { host: "a.b.example.com", port: 443 })).toBe(true);
    expect(isAllowed(list, { host: "example.com", port: 443 })).toBe(false);
    expect(isAllowed(list, { host: "evilexample.com", port: 443 })).toBe(false);
  });

  it("allows an IP literal only by exact entry", () => {
    expect(isAllowed(list, { host: "10.0.0.1", port: 22 })).toBe(true);
    expect(isAllowed(list, { host: "::1", port: 8080 })).toBe(true);
    expect(isAllowed(parseAllow("*.4:443"), { host: "1.2.3.4", port: 443 })).toBe(false);
    expect(isAllowed(list, { host: "1.2.3.4", port: 443 })).toBe(false);
  });

  it("allows nothing with an empty list", () => {
    expect(isAllowed([], { host: "a.example.com", port: 443 })).toBe(false);
  });
});

describe("isIPLiteral", () => {
  it.each([["1.2.3.4", true], ["::1", true], ["[::1]", true], ["a.example.com", false], ["1.2.3", false]])("%s → %s", (h, want) => {
    expect(isIPLiteral(h)).toBe(want);
  });
});
