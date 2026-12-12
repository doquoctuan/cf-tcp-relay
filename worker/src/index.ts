import { connect } from "cloudflare:sockets";
import { handle, type Env, type Sock, type WS } from "./handler";

// Runtime glue only; all behaviour lives in handler.ts and pipe.ts, which are unit-tested.
export default {
  fetch(req: Request, env: Env): Promise<Response> {
    return handle(req, env, {
      connect: (t) => connect({ hostname: t.host, port: t.port }) as unknown as Sock,
      pair: () => {
        const p = new WebSocketPair();
        return [p[0] as unknown as WS, p[1] as unknown as WS];
      },
      upgrade: (client) => new Response(null, { status: 101, webSocket: client as unknown as WebSocket }),
    });
  },
} satisfies ExportedHandler<Env>;
