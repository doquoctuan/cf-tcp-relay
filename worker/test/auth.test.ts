import { describe, expect, it } from "vitest";
import { checkAuth, parseSecrets } from "../src/auth";

const S32 = "s".repeat(32);
const T32 = "t".repeat(40);

describe("parseSecrets", () => {
  it("trims entries and drops ones shorter than 32 chars", () => {
    expect(parseSecrets(" " + S32 + "\n,short, " + T32)).toEqual([S32, T32]);
  });

  it("returns an empty list for missing input", () => {
    expect(parseSecrets(undefined)).toEqual([]);
    expect(parseSecrets("")).toEqual([]);
  });
});

describe("checkAuth", () => {
  it("accepts the right bearer token", async () => {
    expect(await checkAuth("Bearer " + S32, [S32])).toBe(true);
  });

  it("accepts a lowercase scheme and surrounding whitespace", async () => {
    expect(await checkAuth("bearer  " + S32 + " ", [S32])).toBe(true);
  });

  it("accepts any configured secret", async () => {
    expect(await checkAuth("Bearer " + T32, [S32, T32])).toBe(true);
  });

  it.each([["wrong", "Bearer " + "x".repeat(32)], ["null", null], ["basic", "Basic " + S32], ["empty", "Bearer "], ["prefix", "Bearer " + S32.slice(0, 31)]])(
    "rejects %s",
    async (_name, header) => {
      expect(await checkAuth(header, [S32])).toBe(false);
    },
  );

  it("rejects everything when no secrets are configured", async () => {
    expect(await checkAuth("Bearer " + S32, [])).toBe(false);
  });
});
