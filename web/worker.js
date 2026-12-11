"use strict";

/* Runs the Go/WASM interpreter off the main thread, so a slow program
   can be stopped by terminating the worker. */

importScripts("wasm_exec.js");

let ctrl = null;
let dataBuf = null;
let readyVersion = "";

globalThis.prompt = function (message) {
  if (!ctrl || !dataBuf) return "";
  Atomics.store(ctrl, 0, 0);
  self.postMessage({ type: "ask", prompt: message == null ? "" : String(message) });
  const status = Atomics.wait(ctrl, 0, 0, 300000);
  if (status === "timed-out") return "";
  const len = Atomics.load(ctrl, 1);
  // TextDecoder refuses views backed by a SharedArrayBuffer in some engines,
  // so copy the answer into ordinary memory before decoding it.
  const shared = new Uint8Array(dataBuf, 0, len);
  return new TextDecoder().decode(new Uint8Array(shared));
};

self.onmessage = async (ev) => {
  const msg = ev.data || {};

  if (msg.type === "init") {
    ctrl = new Int32Array(msg.control);
    dataBuf = msg.data;
    return;
  }

  if (msg.type === "run") {
    try {
      await booted;
      const res = JSON.parse(self.yumRun(msg.source));
      self.postMessage({ type: "result", id: msg.id, result: res });
    } catch (err) {
      self.postMessage({
        type: "result",
        id: msg.id,
        result: {
          output: "",
          errors: [{ line: 0, col: 0, msg: "worker error: " + err.message }],
        },
      });
    }
  }
};

const booted = (async () => {
  const go = new Go();
  let instance;
  try {
    const resp = await fetch("yum.wasm");
    instance = await WebAssembly.instantiateStreaming(resp, go.importObject);
  } catch (streamErr) {
    const buf = await (await fetch("yum.wasm")).arrayBuffer();
    instance = await WebAssembly.instantiate(buf, go.importObject);
  }

  self.yumReady = () => {
    readyVersion = self.yumVersion || "";
    self.postMessage({ type: "ready", version: readyVersion });
  };

  go.run(instance.instance);
})();

booted.catch((err) => {
  self.postMessage({ type: "error", message: err.message });
});
