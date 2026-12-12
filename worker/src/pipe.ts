import type { Sock, WS } from "./handler";

/** Largest WebSocket message the relay sends; socket reads are split to fit. */
export const MAX_MESSAGE = 64 * 1024;

/**
 * Relays bytes between an accepted WebSocket and a TCP socket until either side ends.
 * Binary messages only (text closes with 1003). Target EOF closes with 1000, socket
 * errors with 1011; a closed or failed WebSocket closes the socket. No half-close.
 */
export function pipe(ws: WS, sock: Sock): Promise<void> {
  ws.accept();
  let finished = false;
  const finish = (code?: number) => {
    if (finished) return;
    finished = true;
    if (code !== undefined) {
      try {
        ws.close(code);
      } catch {
        // already closed
      }
    }
    Promise.resolve()
      .then(() => sock.close())
      .catch(() => {});
  };

  const writer = sock.writable.getWriter();
  let writes = Promise.resolve();
  ws.addEventListener("message", (ev: { data: unknown }) => {
    if (finished) return;
    const data = ev.data;
    let chunk: Uint8Array;
    if (data instanceof ArrayBuffer) chunk = new Uint8Array(data);
    else if (ArrayBuffer.isView(data)) chunk = new Uint8Array(data.buffer, data.byteOffset, data.byteLength);
    else return finish(1003);
    writes = writes.then(() => writer.write(chunk)).catch(() => finish(1011));
  });
  ws.addEventListener("close", () => finish());
  ws.addEventListener("error", () => finish());

  return (async () => {
    const reader = sock.readable.getReader();
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done || finished) break;
        for (let o = 0; o < value.byteLength; o += MAX_MESSAGE) ws.send(value.subarray(o, o + MAX_MESSAGE));
      }
      finish(1000);
    } catch {
      finish(1011);
    }
  })();
}
