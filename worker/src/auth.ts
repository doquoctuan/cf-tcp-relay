const MIN_SECRET_LENGTH = 32;

/** Splits SECRETS on commas; entries shorter than 32 chars are ignored. */
export function parseSecrets(raw: string | undefined): string[] {
  return (raw ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter((s) => s.length >= MIN_SECRET_LENGTH);
}

async function sha256(s: string): Promise<Uint8Array> {
  return new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s)));
}

/**
 * Checks "Authorization: Bearer <secret>" against every configured secret.
 * Digests are compared in constant time and every secret is checked, so timing
 * reveals neither the secret nor which one matched.
 */
export async function checkAuth(header: string | null, secrets: string[]): Promise<boolean> {
  const m = /^bearer\s+(.+)$/i.exec(header?.trim() ?? "");
  if (!m || secrets.length === 0) return false;
  const got = await sha256(m[1].trim());
  let ok = false;
  for (const s of secrets) {
    const want = await sha256(s);
    let diff = 0;
    for (let i = 0; i < want.length; i++) diff |= want[i] ^ got[i];
    ok = ok || diff === 0;
  }
  return ok;
}
