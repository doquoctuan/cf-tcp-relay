# cf-tcp-relay protocol, v1

One TCP connection per WebSocket. The client does any TLS itself, end to end with the target; the relay only moves bytes.

## Request

```
GET /v1/connect?host=<hostname or IP>&port=<1-65535>
Upgrade: websocket
Authorization: Bearer <secret>
```

- `host` is case-insensitive; a trailing dot and IPv6 brackets are ignored.
- `port` is decimal digits only.
- The `Bearer` scheme is case-insensitive; whitespace around the token is ignored.

## Checks

Before upgrading, the relay checks in this order. The first failure is answered with plain HTTP and a JSON body `{"error": "<code>"}`.

| # | Condition | Status | `error` |
|---|-----------|--------|---------|
| 1 | No usable `SECRETS` (none ≥ 32 chars) or empty `ALLOW` | 503 | `relay_not_configured` |
| 2 | Path is not `/v1/connect` | 404 | `not_found` |
| 3 | Not a WebSocket upgrade | 426 | `upgrade_required` |
| 4 | Missing or invalid `host` / `port` | 400 | `bad_target` |
| 5 | Token matches no secret | 401 | `unauthorized` |
| 6 | `host:port` not on the allowlist | 403 | `forbidden_target` |
| 7 | TCP connect fails or takes over 10 s | 502 | `connect_failed` |

Only when the TCP connection is open does the relay answer `101 Switching Protocols`. A client therefore sees every failure before it has a connection.

## Allowlist (`ALLOW`)

Entries are comma-separated `host:port`. A port is required on every entry.

- `api.example.com:443` matches exactly that host and port.
- `*.example.com:443` matches any subdomain at any depth (`a.example.com`, `a.b.example.com`). It does not match `example.com` itself.
- IP literals (`10.0.0.1:22`, `[::1]:8080`) match only an exact entry; wildcards never match an IP.

## Relaying

- **Messages:** the relay uses binary messages only. A text message from the client closes the WebSocket with **1003**.
- **Client → target:** each message is written to the TCP socket in arrival order. At most **16 MiB** may wait for a slow target; past that the relay closes with **1011**.
- **Target → client:** each read from the socket is sent as one or more messages of at most **64 KiB**. A client must accept messages up to 64 KiB.

## Closing

| Event | Effect |
|-------|--------|
| Target closes (EOF) | WebSocket closed with **1000** |
| Socket read or write error | WebSocket closed with **1011** |
| Client closes the WebSocket, or it errors | TCP socket closed |

v1 has no half-close: once either side ends, the whole relay ends.
