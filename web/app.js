"use strict";

/* ------------------------------------------------------------------
   Elements
   ------------------------------------------------------------------ */

const byId = (id) => document.getElementById(id);

const editor = byId("editor");
const highlight = byId("highlight");
const highlightCode = byId("highlight-code");
const gutter = byId("gutter");
const gutterInner = byId("gutter-inner");
const activeLine = byId("active-line");
const codeArea = byId("code-area");
const editorPane = byId("editor-pane");

const output = byId("output");
const errorsBox = byId("errors");
const timing = byId("timing");
const statusEl = byId("status");
const cursorEl = byId("cursor");
const charsEl = byId("chars");
const versionEl = byId("version");
const filetab = byId("filetab");
const filenameEl = byId("filename");

const runBtn = byId("run");
const stopBtn = byId("stop");
const openBtn = byId("open");
const saveBtn = byId("save");
const shareBtn = byId("share");
const copyBtn = byId("copy-output");
const wrapBtn = byId("wrap");
const fontDown = byId("font-down");
const fontUp = byId("font-up");
const fontSizeLabel = byId("font-size-label");
const examplesSel = byId("examples");
const fileInput = byId("file");

const guideOpen = byId("guide-open");
const guideClose = byId("guide-close");
const drawer = byId("drawer");
const scrim = byId("scrim");

const askDialog = byId("ask");
const askForm = byId("ask-form");
const askLabel = byId("ask-label");
const askInput = byId("ask-input");
const askCancel = byId("ask-cancel");

const toastEl = byId("toast");
const viewButtons = Array.from(document.querySelectorAll("[data-view-btn]"));

/* ------------------------------------------------------------------
   State
   ------------------------------------------------------------------ */

const STORAGE_KEY = "yum.play.v2";

const DEFAULT_SOURCE = `# Welcome to Yum
make function greet($name):
• if $name is same as "Bob":
•• give "Hey, Bob!" back.
• otherwise:
•• give "Hello, $name!" back.

$people = ["Ann", "Bob", "Cy"].

for each $person in $people:
• say(greet($person)).

$numbers = [3, 5, 7].
say("length: " + length of $numbers).
say("first: " + first item of $numbers).

add 9 to $numbers.
say(join $numbers with " + ").`;

let stored = loadStored();
const params = new URLSearchParams(location.search);
const shared = params.get("s");

let sourceFromShare = null;
if (shared) {
  try {
    sourceFromShare = decodeShare(shared);
  } catch (err) {
    sourceFromShare = null;
  }
}

let fileName = sourceFromShare !== null ? "shared.yum" : stored.name || "program.yum";
let fontSize = clamp(Number(stored.size) || 13.5, 11, 22);
let wrapOn = Boolean(stored.wrap);

editor.value =
  sourceFromShare !== null
    ? sourceFromShare
    : typeof stored.source === "string"
      ? stored.source
      : DEFAULT_SOURCE;

let lastSaved = editor.value;
let gutterCount = -1;
let frame = 0;
let saveTimer = 0;

const errorLines = new Set();

/* Worker state */
let worker = null;
let ready = false;
let running = false;
let runId = 0;
let pendingId = 0;
let control = null;
let dataBuf = null;
let startedAt = 0;
let autoRan = false;

/* Ask dialog state */
let askResolve = null;
let askWarned = false;

/* Guide state */
let lastFocus = null;
let guideTimer = 0;

/* ------------------------------------------------------------------
   Persistence
   ------------------------------------------------------------------ */

function loadStored() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === "object" ? parsed : {};
  } catch (err) {
    return {};
  }
}

function persistNow() {
  try {
    localStorage.setItem(
      STORAGE_KEY,
      JSON.stringify({
        source: editor.value,
        name: fileName,
        size: fontSize,
        wrap: wrapOn,
      }),
    );
  } catch (err) {
    /* storage can be unavailable */
  }
}

function persistSoon() {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(persistNow, 320);
}

window.addEventListener("beforeunload", persistNow);
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "hidden") persistNow();
});

/* ------------------------------------------------------------------
   Rendering
   ------------------------------------------------------------------ */

function clamp(n, min, max) {
  return Math.min(max, Math.max(min, n));
}

function currentLineNumber() {
  return editor.value.slice(0, editor.selectionStart).split("\n").length;
}

function highlightSource(src) {
  if (typeof window.yumHighlight === "function") {
    return window.yumHighlight(src);
  }
  return src.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;") + "\n";
}

function renderHighlight() {
  highlightCode.innerHTML = highlightSource(editor.value);
}

function renderGutter(force) {
  const count = editor.value.split("\n").length;

  if (force || count !== gutterCount) {
    const fragment = document.createDocumentFragment();
    for (let line = 1; line <= count; line++) {
      const span = document.createElement("span");
      span.className = "ln";
      span.dataset.line = String(line);
      span.textContent = String(line);
      fragment.appendChild(span);
    }
    gutterInner.replaceChildren(fragment);
    gutterCount = count;
  }

  applyGutterState();
}

function applyGutterState() {
  const active = currentLineNumber();
  for (const lineEl of gutterInner.children) {
    const line = Number(lineEl.dataset.line);
    lineEl.classList.toggle("is-active", line === active);
    lineEl.classList.toggle("is-error", errorLines.has(line));
  }
}

function updateActiveLine() {
  const line = currentLineNumber();
  const styles = getComputedStyle(editor);
  const lineHeight = parseFloat(styles.lineHeight) || fontSize * 1.7;
  const padTop = parseFloat(styles.paddingTop) || 18;

  activeLine.style.height = lineHeight + "px";
  activeLine.style.transform =
    "translateY(" + (padTop + (line - 1) * lineHeight - editor.scrollTop) + "px)";
}

function updateCursor() {
  const before = editor.value.slice(0, editor.selectionStart);
  const lines = before.split("\n");
  cursorEl.textContent = "Ln " + lines.length + ", Col " + (lines[lines.length - 1].length + 1);
}

function updateChars() {
  const lines = editor.value.split("\n").length;
  charsEl.textContent =
    lines + (lines === 1 ? " line" : " lines") + ", " + editor.value.length + " chars";
}

function updateDirty() {
  filetab.classList.toggle("is-dirty", editor.value !== lastSaved);
}

function renderAll() {
  renderHighlight();
  renderGutter(false);
  updateCursor();
  updateChars();
  updateDirty();
  updateActiveLine();
}

function scheduleRender() {
  if (frame) return;
  frame = requestAnimationFrame(() => {
    frame = 0;
    renderAll();
  });
}

function syncScroll() {
  highlight.scrollTop = editor.scrollTop;
  highlight.scrollLeft = editor.scrollLeft;
  gutterInner.style.transform = "translateY(" + -editor.scrollTop + "px)";
  updateActiveLine();
}

function updateSelection() {
  updateCursor();
  applyGutterState();
  updateActiveLine();
}

/* ------------------------------------------------------------------
   Editing helpers
   ------------------------------------------------------------------ */

function afterEdit() {
  clearShareParam();
  renderAll();
  persistSoon();
}

function clearShareParam() {
  const url = new URL(location.href);
  if (!url.searchParams.has("s")) return;
  url.searchParams.delete("s");
  history.replaceState(null, "", url);
}

function insertText(text) {
  const start = editor.selectionStart;
  const end = editor.selectionEnd;
  editor.setRangeText(text, start, end, "end");
  afterEdit();
}

function lineStartAt(pos) {
  return editor.value.lastIndexOf("\n", pos - 1) + 1;
}

function lineEndAt(pos) {
  const index = editor.value.indexOf("\n", pos);
  return index < 0 ? editor.value.length : index;
}

function lineTextAt(pos) {
  const start = lineStartAt(pos);
  const end = lineEndAt(start);
  return editor.value.slice(start, end);
}

function quoteDepthBefore(pos, quote) {
  let count = 0;
  const start = lineStartAt(pos);
  for (let index = start; index < pos; index++) {
    if (editor.value[index] === "\\") {
      index++;
      continue;
    }
    if (editor.value[index] === quote) count++;
  }
  return count;
}

function bulletPrefix(depth) {
  return depth > 0 ? "•".repeat(depth) + " " : "";
}

function leadingBulletDepth(text) {
  const match = text.match(/^\s*(•\s*)*/);
  if (!match) return { depth: 0, spaces: "" };
  const prefix = match[0];
  return {
    depth: (prefix.match(/•/g) || []).length,
    spaces: (prefix.match(/^\s*/) || [""])[0],
  };
}

function outdentLine(line) {
  if (line.startsWith("• ")) return line.slice(2);
  if (line.startsWith("  ")) return line.slice(2);
  if (line.startsWith(" ")) return line.slice(1);
  return line;
}

function indentBlock(outdent) {
  const start = editor.selectionStart;
  const end = editor.selectionEnd;
  const direction = editor.selectionDirection || "none";
  const first = lineStartAt(start);
  let last = lineEndAt(end);

  // A selection that stops at the start of a line should not indent that line.
  if (start !== end && end === lineStartAt(end)) {
    last = Math.max(first, end - 1);
  }

  const block = editor.value.slice(first, last);
  const lines = block.split("\n");
  const nextLines = [];
  const deltas = [];

  for (const line of lines) {
    const nextLine = outdent ? outdentLine(line) : "  " + line;
    nextLines.push(nextLine);
    deltas.push(nextLine.length - line.length);
  }

  const next = nextLines.join("\n");
  if (next === block) return;

  const mapPosition = (position) => {
    if (position <= first) return position;
    const rel = Math.min(position - first, block.length);
    let lineIndex = 0;
    for (let index = 0; index < rel; index++) {
      if (block[index] === "\n") lineIndex++;
    }
    lineIndex = Math.min(lineIndex, deltas.length - 1);

    let shift = 0;
    for (let index = 0; index <= lineIndex; index++) shift += deltas[index];
    return Math.max(first, position + shift);
  };

  const nextStart = mapPosition(start);
  const nextEnd = mapPosition(end);

  editor.setRangeText(next, first, last, "end");
  editor.setSelectionRange(nextStart, nextEnd, direction);
  afterEdit();
}

function autoIndentOnEnter() {
  const start = editor.selectionStart;
  const end = editor.selectionEnd;
  if (start !== end) return false;

  const lineStart = lineStartAt(start);
  const before = editor.value.slice(lineStart, start);
  const after = editor.value.slice(start, lineEndAt(start));

  if (after.trim() !== "") return false;

  const { depth, spaces } = leadingBulletDepth(before);
  const body = before.replace(/^\s*(•\s*)*/, "");
  let nextDepth = depth;

  if (before.trimEnd().endsWith(":")) {
    nextDepth = depth + 1;
  } else if (body.trim() === "") {
    nextDepth = Math.max(0, depth - 1);
  }

  editor.setRangeText("\n" + spaces + bulletPrefix(nextDepth), start, end, "end");
  afterEdit();
  return true;
}

function toggleComment() {
  const start = editor.selectionStart;
  const end = editor.selectionEnd;
  const first = lineStartAt(start);
  const last = lineEndAt(end);
  const block = editor.value.slice(first, last);
  const lines = block.split("\n");
  const allCommented = lines.every(
    (line) => line.trim() === "" || line.trimStart().startsWith("#"),
  );

  const next = lines
    .map((line) => {
      if (allCommented) return line.replace(/^(\s*)# ?/, "$1");
      if (line.trim() === "") return line;
      return line.replace(/^(\s*)/, "$1# ");
    })
    .join("\n");

  editor.setRangeText(next, first, last, "end");
  afterEdit();
}

/* ------------------------------------------------------------------
   Editing events
   ------------------------------------------------------------------ */

const PAIRS = {
  "(": ")",
  "[": "]",
  "{": "}",
  '"': '"',
  "'": "'",
};

const CLOSERS = { ")": "(", "]": "[", "}": "{", '"': '"', "'": "'" };

editor.addEventListener("input", () => {
  updateDirty();
  scheduleRender();
  persistSoon();
});

editor.addEventListener("scroll", syncScroll);

editor.addEventListener("keydown", (event) => {
  if (event.isComposing) return;

  if (event.key === "Tab") {
    event.preventDefault();
    if (event.shiftKey) {
      const start = editor.selectionStart;
      const end = editor.selectionEnd;
      if (start === end) {
        const startOfLine = lineStartAt(start);
        const line = lineTextAt(start);
        const next = outdentLine(line);
        if (next !== line) {
          const delta = next.length - line.length;
          editor.setRangeText(next, startOfLine, startOfLine + line.length, "end");
          const caret = Math.max(startOfLine, start + delta);
          editor.setSelectionRange(caret, caret);
          afterEdit();
        }
      } else {
        indentBlock(true);
      }
    } else if (editor.selectionStart !== editor.selectionEnd) {
      indentBlock(false);
    } else {
      insertText("  ");
    }
    return;
  }

  if (event.key === "Enter" && !event.shiftKey && !event.ctrlKey && !event.metaKey && !event.altKey) {
    if (autoIndentOnEnter()) {
      event.preventDefault();
      return;
    }
  }

  if ((event.ctrlKey || event.metaKey) && event.key === "/") {
    event.preventDefault();
    toggleComment();
    return;
  }

  if (PAIRS[event.key] && !event.ctrlKey && !event.metaKey && !event.altKey) {
    const start = editor.selectionStart;
    const end = editor.selectionEnd;

    if (start !== end) {
      event.preventDefault();
      const inner = editor.value.slice(start, end);
      editor.setRangeText(
        event.key + inner + PAIRS[event.key],
        start,
        end,
        "end",
      );
      editor.setSelectionRange(start + 1, start + 1 + inner.length);
      afterEdit();
      return;
    }

    const next = editor.value[start] || "";

    if (next === PAIRS[event.key]) {
      event.preventDefault();
      editor.setSelectionRange(start + 1, start + 1);
      updateSelection();
      return;
    }

    if (event.key === '"' || event.key === "'") {
      if (editor.value[start - 1] === event.key || editor.value[start - 1] === "\\") {
        return;
      }
      if (quoteDepthBefore(start, event.key) % 2 === 1) {
        return;
      }
    }

    event.preventDefault();
    editor.setRangeText(event.key + PAIRS[event.key], start, start, "end");
    editor.setSelectionRange(start + 1, start + 1);
    afterEdit();
    return;
  }

  if (event.key === "Backspace" && editor.selectionStart === editor.selectionEnd) {
    const pos = editor.selectionStart;
    const before = editor.value[pos - 1];
    const after = editor.value[pos];
    if (before && after && CLOSERS[after] === before) {
      event.preventDefault();
      editor.setRangeText("", pos - 1, pos + 1, "start");
      afterEdit();
    }
  }
});

document.addEventListener("selectionchange", () => {
  if (document.activeElement === editor) updateSelection();
});

gutter.addEventListener("click", (event) => {
  const lineEl = event.target.closest(".ln");
  if (!lineEl) return;
  focusLine(Number(lineEl.dataset.line));
});

/* ------------------------------------------------------------------
   Status
   ------------------------------------------------------------------ */

function setStatus(text, cls) {
  statusEl.textContent = text;
  statusEl.className = "status-pill" + (cls ? " " + cls : "");
}

function setRunning(on) {
  running = on;
  runBtn.hidden = on;
  stopBtn.hidden = !on;
  runBtn.disabled = on || !ready;
}

function setName(name) {
  fileName = name || "program.yum";
  filenameEl.textContent = fileName;
  persistSoon();
}

/* ------------------------------------------------------------------
   Worker
   ------------------------------------------------------------------ */

function createWorker() {
  worker = null;
  control = null;
  dataBuf = null;

  try {
    worker = new Worker("worker.js");
  } catch (err) {
    setStatus("worker unavailable", "is-error");
    return;
  }

  try {
    const controlBuffer = new SharedArrayBuffer(8);
    control = new Int32Array(controlBuffer);
    dataBuf = new SharedArrayBuffer(256 * 1024);
    worker.postMessage({ type: "init", control: controlBuffer, data: dataBuf });
  } catch (err) {
    // No cross-origin isolation: ask() falls back to an empty answer.
  }

  worker.onmessage = (event) => {
    const message = event.data || {};

    if (message.type === "ready") {
      ready = true;
      versionEl.textContent = "Yum " + (message.version || "");
      setStatus("Ready", "is-ready");
      if (!running) runBtn.disabled = false;
      maybeAutoRun();
      return;
    }

    if (message.type === "error") {
      ready = false;
      setStatus("wasm failed", "is-error");
      addPlainError("Could not load yum.wasm: " + message.message);
      return;
    }

    if (message.type === "ask") {
      if (control && dataBuf) {
        handleAsk(message.prompt);
      } else if (!askWarned) {
        askWarned = true;
        toast("Interactive input needs a cross-origin isolated page; this host is not sending the required headers.");
      }
      return;
    }

    if (message.type === "result") {
      if (message.id !== pendingId) return;
      pendingId = 0;
      setRunning(false);
      renderResult(message.result);
    }
  };

  worker.onerror = (event) => {
    ready = false;
    setRunning(false);
    setStatus("worker error", "is-error");
    addPlainError("Worker error: " + (event.message || "unknown"));
  };
}

function maybeAutoRun() {
  if (autoRan) return;
  autoRan = true;

  if (!editor.value.trim()) return;
  // Never open a prompt or a surprise loop just because a page loaded.
  if (/\bask\s*\(/.test(editor.value)) return;
  run();
}

/* ------------------------------------------------------------------
   Run
   ------------------------------------------------------------------ */

function run() {
  if (!ready || running || !worker) return;

  output.textContent = "";
  output.classList.add("is-empty");
  output.dataset.empty = "Running…";
  errorsBox.replaceChildren();
  errorLines.clear();
  applyGutterState();

  if (isNarrow()) setView("output");

  setRunning(true);
  setStatus("Running", "is-running");
  timing.hidden = true;

  startedAt = performance.now();
  pendingId = ++runId;
  worker.postMessage({ id: pendingId, type: "run", source: editor.value });
}

function stop() {
  if (!running) return;

  if (askResolve) {
    settleAsk("");
    try {
      askDialog.close();
    } catch (err) {
      /* ignore */
    }
  }

  if (worker) worker.terminate();
  worker = null;
  ready = false;
  pendingId = 0;
  setRunning(false);
  runBtn.disabled = true;
  setStatus("Stopped");
  toast("The run was stopped, and anything it produced was discarded.");
  createWorker();
}

function renderResult(result) {
  const text = result.output || "";
  const errors = result.errors || [];

  output.textContent = text;
  output.classList.toggle("is-empty", text === "");
  output.dataset.empty = errors.length
    ? "It stopped before it could print anything."
    : "It ran fine, but it never printed anything.";
  errorsBox.replaceChildren();
  errorLines.clear();

  for (const problem of errors) {
    if (problem.line) errorLines.add(problem.line);

    const item = document.createElement("button");
    item.type = "button";
    item.className = "error-item";

    if (problem.line) {
      const tag = document.createElement("span");
      tag.className = "error-line";
      tag.textContent =
        problem.col && problem.col > 1
          ? "Line " + problem.line + ":" + problem.col
          : "Line " + problem.line;
      item.appendChild(tag);
      item.title = "Go to line " + problem.line;
      item.addEventListener("click", () => {
        focusLine(problem.line);
        if (isNarrow()) setView("code", true);
      });
    }

    item.appendChild(document.createTextNode(problem.msg));
    errorsBox.appendChild(item);
  }

  applyGutterState();

  const elapsed = Math.max(0, Math.round(performance.now() - startedAt));

  if (errors.length) {
    setStatus(errors.length + (errors.length === 1 ? " error" : " errors"), "is-error");
    timing.hidden = true;
  } else {
    setStatus("Ready", "is-ready");
    timing.textContent = elapsed + " ms";
    timing.hidden = false;
  }
}

function addPlainError(message) {
  const item = document.createElement("button");
  item.type = "button";
  item.className = "error-item";
  item.appendChild(document.createTextNode(message));
  errorsBox.appendChild(item);
}

function focusLine(line) {
  const lines = editor.value.split("\n");
  if (line < 1) line = 1;
  if (line > lines.length) line = lines.length;

  let start = 0;
  for (let index = 0; index < line - 1; index++) {
    start += lines[index].length + 1;
  }
  const end = start + (lines[line - 1] || "").length;

  editor.focus();
  editor.setSelectionRange(start, end);

  const styles = getComputedStyle(editor);
  const lineHeight = parseFloat(styles.lineHeight) || fontSize * 1.7;
  editor.scrollTop = Math.max(0, (line - 1) * lineHeight - editor.clientHeight / 3);

  updateSelection();
  syncScroll();
}

/* ------------------------------------------------------------------
   Ask dialog
   ------------------------------------------------------------------ */

function showAsk(prompt) {
  return new Promise((resolve) => {
    askResolve = resolve;
    askLabel.textContent = prompt || "The program is asking for a line of input.";
    askInput.value = "";

    if (typeof askDialog.showModal === "function") {
      askDialog.showModal();
    } else {
      askDialog.setAttribute("open", "");
    }

    setTimeout(() => askInput.focus(), 0);
  });
}

function settleAsk(value) {
  const resolve = askResolve;
  askResolve = null;
  if (resolve) resolve(value);
}

function handleAsk(prompt) {
  showAsk(prompt).then((answer) => {
    if (!control || !dataBuf) return;

    const bytes = new TextEncoder().encode(answer);
    const length = Math.min(bytes.length, dataBuf.byteLength);
    new Uint8Array(dataBuf, 0, length).set(bytes.subarray(0, length));
    Atomics.store(control, 1, length);
    Atomics.store(control, 0, 1);
    Atomics.notify(control, 0);
  });
}

askForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const value = askInput.value;
  settleAsk(value);
  try {
    askDialog.close();
  } catch (err) {
    /* ignore */
  }
});

askCancel.addEventListener("click", () => {
  settleAsk("");
  try {
    askDialog.close();
  } catch (err) {
    /* ignore */
  }
});

askDialog.addEventListener("cancel", (event) => {
  event.preventDefault();
  settleAsk("");
  try {
    askDialog.close();
  } catch (err) {
    /* ignore */
  }
});

askDialog.addEventListener("close", () => {
  if (askResolve) settleAsk("");
});

/* ------------------------------------------------------------------
   Files and sharing
   ------------------------------------------------------------------ */

function readFile(file) {
  if (!file) return;

  file
    .text()
    .then((text) => {
      editor.value = text;
      setName(file.name);
      lastSaved = text;
      renderAll();
      persistNow();
      if (ready) run();
    })
    .catch((err) => {
      toast("Could not read " + file.name + ": " + err.message);
    });
}

function saveFile() {
  let name = fileName.trim() || "program.yum";
  if (!/\.yum$/i.test(name)) {
    name = name.replace(/\.[^.]*$/, "") + ".yum";
  }

  const blob = new Blob([editor.value], { type: "text/plain;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.appendChild(link);
  link.click();
  link.remove();

  setTimeout(() => URL.revokeObjectURL(url), 1000);
  lastSaved = editor.value;
  updateDirty();
}

function shareProgram() {
  const encoded = encodeShare(editor.value);

  if (encoded.length > 60000) {
    toast("This program is too long to fit in a link.");
    return;
  }

  const url = new URL(location.href);
  url.searchParams.set("s", encoded);
  url.hash = "";
  history.replaceState(null, "", url);

  copyText(url.toString()).then((ok) => {
    toast(ok ? "The link is on your clipboard." : "The link is waiting in your address bar.");
  });
}

function copyText(text) {
  if (navigator.clipboard && navigator.clipboard.writeText) {
    return navigator.clipboard.writeText(text).then(
      () => true,
      () => fallbackCopy(text),
    );
  }
  return Promise.resolve(fallbackCopy(text));
}

function fallbackCopy(text) {
  try {
    const area = document.createElement("textarea");
    area.value = text;
    area.style.position = "fixed";
    area.style.opacity = "0";
    document.body.appendChild(area);
    area.select();
    const ok = document.execCommand("copy");
    area.remove();
    return ok;
  } catch (err) {
    return false;
  }
}

function encodeShare(text) {
  const bytes = new TextEncoder().encode(text);
  let binary = "";
  const chunk = 0x8000;
  for (let index = 0; index < bytes.length; index += chunk) {
    binary += String.fromCharCode.apply(null, bytes.subarray(index, index + chunk));
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function decodeShare(encoded) {
  let base64 = encoded.replace(/-/g, "+").replace(/_/g, "/");
  while (base64.length % 4) base64 += "=";
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index++) {
    bytes[index] = binary.charCodeAt(index);
  }
  return new TextDecoder().decode(bytes);
}

/* ------------------------------------------------------------------
   Font size, wrapping, view
   ------------------------------------------------------------------ */

function applyFontSize(save) {
  document.documentElement.style.setProperty("--code-size", fontSize + "px");
  fontSizeLabel.textContent = Number.isInteger(fontSize) ? String(fontSize) : fontSize.toFixed(1);
  if (save) persistNow();
  updateActiveLine();
}

function changeFont(delta) {
  fontSize = clamp(Math.round((fontSize + delta) * 2) / 2, 11, 22);
  applyFontSize(true);
}

function applyWrap(save) {
  codeArea.classList.toggle("is-wrapped", wrapOn);
  editor.setAttribute("wrap", wrapOn ? "soft" : "off");
  wrapBtn.setAttribute("aria-pressed", String(wrapOn));
  if (save) persistNow();
  syncScroll();
}

function setView(view, focusEditor) {
  document.body.dataset.view = view;
  for (const button of viewButtons) {
    button.setAttribute("aria-selected", String(button.dataset.viewBtn === view));
  }
  if (view === "code") {
    if (focusEditor) editor.focus();
    syncScroll();
  }
}

function isNarrow() {
  return window.matchMedia("(max-width: 900px)").matches;
}

/* ------------------------------------------------------------------
   Guide drawer
   ------------------------------------------------------------------ */

function reducedMotion() {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function openGuide() {
  if (!drawer.hidden) return;

  lastFocus = document.activeElement;
  clearTimeout(guideTimer);
  drawer.hidden = false;
  scrim.hidden = false;
  guideOpen.setAttribute("aria-expanded", "true");

  requestAnimationFrame(() => {
    drawer.classList.add("is-open");
    scrim.classList.add("is-open");
  });

  guideClose.focus();
}

function closeGuide() {
  if (drawer.hidden) return;

  drawer.classList.remove("is-open");
  scrim.classList.remove("is-open");
  guideOpen.setAttribute("aria-expanded", "false");
  clearTimeout(guideTimer);

  const finish = () => {
    if (!drawer.classList.contains("is-open")) {
      drawer.hidden = true;
      scrim.hidden = true;
    }
  };

  if (reducedMotion()) finish();
  else guideTimer = setTimeout(finish, 360);

  if (lastFocus && typeof lastFocus.focus === "function") lastFocus.focus();
}

function trapGuideFocus(event) {
  if (drawer.hidden || !drawer.classList.contains("is-open") || event.key !== "Tab") {
    return false;
  }

  const items = Array.from(
    drawer.querySelectorAll(
      'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
    ),
  ).filter((item) => item.offsetParent !== null || item === document.activeElement);

  if (!items.length) return false;

  const first = items[0];
  const last = items[items.length - 1];
  const active = document.activeElement;

  if (event.shiftKey && (active === first || !drawer.contains(active))) {
    event.preventDefault();
    last.focus();
    return true;
  }

  if (!event.shiftKey && (active === last || !drawer.contains(active))) {
    event.preventDefault();
    first.focus();
    return true;
  }

  return false;
}

/* ------------------------------------------------------------------
   Toast
   ------------------------------------------------------------------ */

let toastTimer = 0;

function toast(message) {
  toastEl.textContent = message;
  toastEl.classList.add("is-open");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toastEl.classList.remove("is-open"), 1900);
}

/* ------------------------------------------------------------------
   Wiring
   ------------------------------------------------------------------ */

runBtn.addEventListener("click", run);
stopBtn.addEventListener("click", stop);
openBtn.addEventListener("click", () => fileInput.click());
saveBtn.addEventListener("click", saveFile);
shareBtn.addEventListener("click", shareProgram);

copyBtn.addEventListener("click", () => {
  copyText(output.textContent).then((ok) => {
    copyBtn.textContent = ok ? "Copied" : "Failed";
    setTimeout(() => {
      copyBtn.textContent = "Copy";
    }, 1200);
  });
});

fileInput.addEventListener("change", () => {
  const file = fileInput.files[0];
  fileInput.value = "";
  readFile(file);
});

examplesSel.addEventListener("change", () => {
  const choice = examplesSel.value;
  examplesSel.value = "";
  if (!choice) return;

  if (choice === "welcome") {
    editor.value = DEFAULT_SOURCE;
    setName("program.yum");
    lastSaved = editor.value;
    renderAll();
    persistNow();
    if (ready) run();
    return;
  }

  fetch(choice)
    .then((response) => {
      if (!response.ok) throw new Error("HTTP " + response.status);
      return response.text();
    })
    .then((text) => {
      editor.value = text;
      setName(choice.split("/").pop());
      lastSaved = text;
      renderAll();
      persistNow();
      if (ready) run();
    })
    .catch((err) => toast("Could not load example: " + err.message));
});

fontDown.addEventListener("click", () => changeFont(-1));
fontUp.addEventListener("click", () => changeFont(1));

wrapBtn.addEventListener("click", () => {
  wrapOn = !wrapOn;
  applyWrap(true);
});

viewButtons.forEach((button, index) => {
  button.addEventListener("click", () =>
    setView(button.dataset.viewBtn, button.dataset.viewBtn === "code"),
  );

  button.addEventListener("keydown", (event) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    const step = event.key === "ArrowRight" ? 1 : -1;
    const next = viewButtons[(index + step + viewButtons.length) % viewButtons.length];
    setView(next.dataset.viewBtn, next.dataset.viewBtn === "code");
    next.focus();
  });
});

guideOpen.addEventListener("click", openGuide);
guideClose.addEventListener("click", closeGuide);
scrim.addEventListener("click", closeGuide);

document.addEventListener("keydown", (event) => {
  if (trapGuideFocus(event)) return;

  if (event.key === "Escape") {
    if (!askDialog.open && !drawer.hidden) closeGuide();
    return;
  }

  if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
    event.preventDefault();
    if (!askDialog.open) run();
    return;
  }

  if ((event.ctrlKey || event.metaKey) && (event.key === "s" || event.key === "S")) {
    event.preventDefault();
    saveFile();
  }
});

/* Drag and drop */

function hasFiles(event) {
  return Boolean(
    event.dataTransfer &&
      Array.from(event.dataTransfer.types || []).includes("Files"),
  );
}

let dragDepth = 0;

document.addEventListener("dragenter", (event) => {
  if (!hasFiles(event)) return;
  event.preventDefault();
  dragDepth++;
  editorPane.classList.add("is-dropping");
});

document.addEventListener("dragover", (event) => {
  if (hasFiles(event)) event.preventDefault();
});

document.addEventListener("dragleave", () => {
  dragDepth = Math.max(0, dragDepth - 1);
  if (dragDepth === 0) editorPane.classList.remove("is-dropping");
});

document.addEventListener("drop", (event) => {
  if (!event.dataTransfer) return;
  event.preventDefault();
  dragDepth = 0;
  editorPane.classList.remove("is-dropping");
  readFile(event.dataTransfer.files[0]);
});

/* ------------------------------------------------------------------
   Boot
   ------------------------------------------------------------------ */

editor.setAttribute("wrap", wrapOn ? "soft" : "off");
codeArea.classList.toggle("is-wrapped", wrapOn);
wrapBtn.setAttribute("aria-pressed", String(wrapOn));

filenameEl.textContent = fileName;
applyFontSize(false);
renderAll();

createWorker();

if (location.hash === "#guide") {
  setTimeout(openGuide, 260);
}
