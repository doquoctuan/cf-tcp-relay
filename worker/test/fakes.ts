import type { Sock, WS } from "../src/handler";

export type FakeWS = WS & {
  accepted: boolean;
  sent: Uint8Array[];
  closes: number[];
  emit(type: "message" | "close" | "error", ev?: unknown): void;
};

export function fakeWS(): FakeWS {
  const listeners: Record<string, ((ev: any) => void)[]> = {};
  const ws: FakeWS = {
    binaryType: "blob",
    accepted: false,
    sent: [],
    closes: [],
    accept() {
      ws.accepted = true;
    },
    send(data) {
      ws.sent.push(new Uint8Array(data instanceof ArrayBuffer ? data : data.slice()));
    },
    close(code) {
      ws.closes.push(code ?? 1005);
    },
    addEventListener(type, fn) {
      (listeners[type] ??= []).push(fn);
    },
    emit(type, ev) {
      for (const fn of listeners[type] ?? []) fn(ev ?? {});
    },
  };
  return ws;
}

export type FakeSock = Sock & {
  closed: number;
  /** Bytes the relay wrote towards the target. */
  written: Uint8Array[];
  /** Feed bytes as if the target sent them. */
  target: WritableStreamDefaultWriter<Uint8Array>;
};

export function fakeSock(opened: Promise<unknown> = Promise.resolve()): FakeSock {
  const fromTarget = new TransformStream<Uint8Array, Uint8Array>();
  const written: Uint8Array[] = [];
  const sock: FakeSock = {
    closed: 0,
    written,
    opened,
    readable: fromTarget.readable,
    writable: new WritableStream<Uint8Array>({ write: (c) => void written.push(c) }),
    target: fromTarget.writable.getWriter(),
    async close() {
      sock.closed++;
    },
  };
  return sock;
}
