import { describe, expect, it, vi } from "vitest";
import { pipe } from "../src/pipe";
import { fakeSock, fakeWS } from "./fakes";

const bytes = (...b: number[]) => new Uint8Array(b);
const concat = (parts: Uint8Array[]) => {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let o = 0;
  for (const p of parts) {
    out.set(p, o);
    o += p.length;
  }
  return out;
};

describe("pipe", () => {
  it("accepts the websocket", () => {
    const ws = fakeWS();
    void pipe(ws, fakeSock());
    expect(ws.accepted).toBe(true);
  });

  it("asks the runtime for ArrayBuffer messages (workerd defaults to Blob)", () => {
    const ws = fakeWS();
    void pipe(ws, fakeSock());
    expect(ws.binaryType).toBe("arraybuffer");
  });

  it("closes with 1011 when too much client data is queued for a slow target", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    sock.writable = new WritableStream<Uint8Array>({ write: () => new Promise(() => {}) }, { highWaterMark: 1 });
    void pipe(ws, sock, 1000);
    for (let i = 0; i < 5; i++) ws.emit("message", { data: new Uint8Array(300).buffer });
    await vi.waitFor(() => expect(ws.closes).toEqual([1011]));
    expect(sock.closed).toBeGreaterThan(0);
  });

  it("keeps relaying while the queue stays under the cap", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    void pipe(ws, sock, 1000);
    for (let i = 0; i < 10; i++) {
      ws.emit("message", { data: new Uint8Array(300).buffer });
      await vi.waitFor(() => expect(concat(sock.written).length).toBe((i + 1) * 300));
    }
    expect(ws.closes).toEqual([]);
  });

  it("writes websocket messages to the socket in order", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    void pipe(ws, sock);
    ws.emit("message", { data: bytes(1, 2).buffer });
    ws.emit("message", { data: bytes(3).buffer });
    await vi.waitFor(() => expect(Array.from(concat(sock.written))).toEqual([1, 2, 3]));
  });

  it("splits large socket reads into 64 KiB messages", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    void pipe(ws, sock);
    const big = new Uint8Array(200_000).map((_, i) => i % 251);
    await sock.target.write(big);
    await vi.waitFor(() => expect(ws.sent.map((m) => m.length)).toEqual([65536, 65536, 65536, 3392]));
    expect(concat(ws.sent)).toEqual(big);
  });

  it("closes the websocket with 1000 when the target ends", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    void pipe(ws, sock);
    await sock.target.close();
    await vi.waitFor(() => expect(ws.closes).toEqual([1000]));
  });

  it("closes the websocket with 1011 when the target read fails", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    void pipe(ws, sock);
    await sock.target.abort(new Error("reset"));
    await vi.waitFor(() => expect(ws.closes).toEqual([1011]));
  });

  it("rejects text messages with 1003 and closes the socket", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    void pipe(ws, sock);
    ws.emit("message", { data: "hello" });
    await vi.waitFor(() => expect(ws.closes).toContain(1003));
    expect(sock.closed).toBeGreaterThan(0);
    expect(sock.written).toHaveLength(0);
  });

  it("closes the socket when the websocket closes", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    void pipe(ws, sock);
    ws.emit("close", { code: 1000 });
    await vi.waitFor(() => expect(sock.closed).toBeGreaterThan(0));
  });

  it("tolerates closing both sides more than once", async () => {
    const ws = fakeWS();
    const sock = fakeSock();
    sock.close = async () => {
      sock.closed++;
      if (sock.closed > 1) throw new Error("already closed");
    };
    void pipe(ws, sock);
    ws.emit("close", {});
    ws.emit("error", {});
    await sock.target.close();
    await vi.waitFor(() => expect(sock.closed).toBeGreaterThan(0));
  });
});
