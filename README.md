# cf-tcp-relay

A small Cloudflare Worker that relays TCP connections to hosts on an allowlist, plus a Go client. Your server's outbound connections leave from Cloudflare instead of from your own IP.

```
your app ──WebSocket (wss)──▶ Worker ──TCP (connect())──▶ target
   └────────────── TLS, end to end ──────────────────────────┘
```

## Why not just `fetch()` from a Worker?

- **The header.** Every `fetch()` a Worker makes carries a `CF-Worker: <your zone>` header, and a Worker can't remove it.
- **No header here.** This relay opens a raw TCP socket instead (`cloudflare:sockets`), so no HTTP headers are added.
- **TLS stays end to end.** Your client does TLS directly with the target, so the Worker only moves ciphertext. It can't read or change your traffic.

## Quick start

You need a Cloudflare account. A separate account, not linked to your own domains, is best.

```sh
cd worker
pnpm install
pnpm exec wrangler login
```

1. In `worker/wrangler.toml`, change `name` to something neutral that doesn't point back to you or your project. It becomes `<name>.<subdomain>.workers.dev`.

   Then set the hosts your apps need. An empty allowlist refuses everything:

   ```toml
   [vars]
   ALLOW = "api.example.com:443,*.example.org:443"
   ```

2. Set one or more secrets, comma-separated, each at least 32 characters:

   ```sh
   openssl rand -base64 48 | tee .cf-relay-secret | pnpm exec wrangler secret put SECRETS
   ```

3. Deploy to a neutral `*.workers.dev` name:

   ```sh
   pnpm exec wrangler deploy
   ```

4. Smoke test (no `Cf-Worker` header should appear in the output):

   ```sh
   RELAY_URL=https://<name>.<subdomain>.workers.dev RELAY_SECRET=<secret> \
     go run ./examples/fetch https://httpbin.org/headers
   ```

   Run this from the repo root (`cd ..` first). For this test, `httpbin.org:443` must be in `ALLOW`. Remove it afterwards.

   **Keeping the allowlist private:** in a public fork, `ALLOW` in `wrangler.toml` is committed to git. To keep it out, delete the `ALLOW` line under `[vars]` and run `pnpm exec wrangler secret put ALLOW` instead.

## Go usage

Requires Go 1.26 or newer.

```sh
go get github.com/doquoctuan/cf-tcp-relay/relay@latest
```

```go
import "github.com/doquoctuan/cf-tcp-relay/relay"

d := &relay.Dialer{URL: os.Getenv("RELAY_URL"), Secret: os.Getenv("RELAY_SECRET")}
client := &http.Client{Transport: &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true}}
```

- `DialContext` returns a plain `net.Conn`, so anything that accepts a dialer can use it.
- Go still does TLS for `https://` URLs, verifying the target's certificate as usual.
- Refusals are `*relay.Error` values. Check them with `errors.Is(err, relay.ErrUnauthorized)`, `ErrForbiddenTarget`, `ErrConnectFailed`, `ErrNotConfigured` or `ErrBadTarget`.

Other languages can speak the same protocol: see [docs/protocol.md](docs/protocol.md).

## Security model

- **Access control.** The secret plus the allowlist is the whole of it. Someone who steals a secret can reach only the hosts in `ALLOW`.
- **Fails closed.** Without a valid secret or a non-empty allowlist, the relay refuses every request.
- **Encryption.** TLS is end to end between your client and the target. The relay adds no headers.
- **What the target sees.** It sees Cloudflare's egress IPs, which are shared and change over time, and no `CF-Worker` header. It still sees everything at the application level: cookies, tokens, accounts. **The relay hides your network origin, not who you are.**
- **Rotating a secret.** Add the new secret alongside the old one, move your clients to it, then remove the old one.
- **Keep it narrow.** Don't publish your deployment URL, and don't widen `ALLOW` beyond what your apps need.
- **No logging.** The Worker never logs targets, payloads or secrets. Observability is off in `wrangler.toml` on purpose, because invocation logs would record each target's `?host=`. If you turn it on to look at CPU time, turn it off again afterwards.

## Limits

- **Billing.** Each relayed connection is one Worker request. Free covers 100,000 requests a day, and outbound traffic is not billed.
- **CPU time on Free.** Free plan CPU is 10 ms per request. Whether long-lived connections stay within it is not yet verified. If connections drop under load, use the Paid plan and raise `limits.cpu_ms` in `wrangler.toml`.
- **Long connections end.** Cloudflare can close a connection during runtime updates, after about 20 minutes. Clients should expect to reconnect; Go's `http.Transport` already does.
- **Slow targets.** Data from your client that is waiting for the target is capped at 16 MiB per connection. Past that, the relay closes the connection with 1011. The other direction can't be capped: Workers give no way to see how much a WebSocket still has to send.
- **Unreachable targets.** Workers can't open TCP connections to Cloudflare's own IP ranges.
- **Not supported:** UDP and half-close.

## Cloudflare's terms

Check Cloudflare's current terms yourself before you deploy. This project is meant as a private egress for your own applications, with an allowlist. It is not a proxy or VPN service for other people. Don't run it as one.

## Development

```sh
cd worker && pnpm test && pnpm typecheck   # Worker unit tests
go test -race ./...                        # Go client
scripts/e2e.sh                             # Go client against the real Worker in workerd (wrangler dev)
```

## Prior art

The idea of tunnelling TCP over a WebSocket into a Worker's `connect()` comes from [bnkrr/cf-socks](https://github.com/bnkrr/cf-socks), a broader tool with a SOCKS5 agent. No code is shared with it.

## License

MIT
