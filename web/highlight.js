"use strict";

/* A tiny, dependency-free Yum syntax highlighter.
   Returns HTML that mirrors the source character-for-character, so it can sit
   directly behind a transparent textarea. */
(() => {
  const CONTROL = new Set([
    "make", "function", "give", "back", "if", "otherwise", "while", "for",
    "each", "repeat", "times", "stop", "skip", "and", "or", "not", "true",
    "false", "nothing", "in", "from", "to", "number", "text", "string",
    "boolean", "list",
  ]);

  const BUILTIN = new Set([
    "say", "ask", "length", "item", "first", "last", "join", "add", "remove",
  ]);

  const WORD = new Set([
    "is", "same", "as", "literally", "more", "less", "at", "least", "most",
    "bigger", "smaller", "than", "with", "of", "the", "a", "an", "it", "its",
    "this", "that", "called", "named", "variable", "set", "has",
  ]);

  function esc(text) {
    return text
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
  }

  function span(cls, text) {
    return '<span class="' + cls + '">' + esc(text) + "</span>";
  }

  function highlight(src) {
    const n = src.length;
    let i = 0;
    let out = "";

    while (i < n) {
      const c = src[i];

      if (c === "#") {
        let j = src.indexOf("\n", i);
        if (j < 0) j = n;
        out += span("tok-comment", src.slice(i, j));
        i = j;
        continue;
      }

      if (c === '"' || c === "'") {
        const quote = c;
        let j = i + 1;
        let html = '<span class="tok-str">' + esc(quote);

        while (j < n) {
          const ch = src[j];

          if (ch === "\\" && j + 1 < n) {
            html += span("tok-esc", src.slice(j, j + 2));
            j += 2;
            continue;
          }

          if (ch === quote) {
            html += esc(quote);
            j++;
            break;
          }

          if (ch === "$" && j + 1 < n && /[A-Za-z_]/.test(src[j + 1])) {
            let k = j + 2;
            while (k < n && /[A-Za-z0-9_]/.test(src[k])) k++;
            html += span("tok-interp", src.slice(j, k));
            j = k;
            continue;
          }

          html += esc(ch);
          j++;
        }

        out += html + "</span>";
        i = j;
        continue;
      }

      if (c === "$" && i + 1 < n && /[A-Za-z_]/.test(src[i + 1])) {
        let j = i + 2;
        while (j < n && /[A-Za-z0-9_]/.test(src[j])) j++;
        out += span("tok-var", src.slice(i, j));
        i = j;
        continue;
      }

      if (c >= "0" && c <= "9") {
        let j = i + 1;
        while (j < n && src[j] >= "0" && src[j] <= "9") j++;
        if (src[j] === "." && src[j + 1] >= "0" && src[j + 1] <= "9") {
          j++;
          while (j < n && src[j] >= "0" && src[j] <= "9") j++;
        }
        out += span("tok-num", src.slice(i, j));
        i = j;
        continue;
      }

      if (/[A-Za-z_]/.test(c)) {
        let j = i + 1;
        while (j < n && /[A-Za-z0-9_]/.test(src[j])) j++;
        const raw = src.slice(i, j);
        const word = raw.toLowerCase();

        if (CONTROL.has(word)) out += span("tok-kw", raw);
        else if (BUILTIN.has(word)) out += span("tok-fn", raw);
        else if (WORD.has(word)) out += span("tok-word", raw);
        else out += esc(raw);

        i = j;
        continue;
      }

      if (c === "•") {
        out += span("tok-bullet", c);
        i++;
        continue;
      }

      if (",.:()[]".includes(c)) {
        out += span("tok-punc", c);
        i++;
        continue;
      }

      if ("+-*/%".includes(c)) {
        out += span("tok-op", c);
        i++;
        continue;
      }

      out += esc(c);
      i++;
    }

    // A trailing newline keeps the final (possibly empty) line the same height
    // in the highlight layer as it is in the textarea.
    return out + "\n";
  }

  window.yumHighlight = highlight;

  document.addEventListener("DOMContentLoaded", () => {
    document.querySelectorAll("[data-code]").forEach((el) => {
      el.innerHTML = highlight(el.textContent);
    });
  });
})();
