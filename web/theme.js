"use strict";

/* Shared light/dark controller for the landing page and the playground. */
(() => {
  const KEY = "yum.theme";
  const root = document.documentElement;
  const prefersDark = window.matchMedia("(prefers-color-scheme: dark)");

  function stored() {
    try {
      const value = localStorage.getItem(KEY);
      return value === "light" || value === "dark" ? value : null;
    } catch (err) {
      return null;
    }
  }

  function current() {
    return (
      root.dataset.theme ||
      stored() ||
      (prefersDark.matches ? "dark" : "light")
    );
  }

  function apply(theme, save) {
    root.dataset.theme = theme;
    if (save) {
      try {
        localStorage.setItem(KEY, theme);
      } catch (err) {
        /* storage can be unavailable */
      }
    }

    const next = theme === "dark" ? "light" : "dark";
    document.querySelectorAll("[data-theme-toggle]").forEach((btn) => {
      btn.setAttribute("aria-label", "Switch to " + next + " theme");
      btn.setAttribute("aria-pressed", String(theme === "dark"));
    });

    document.dispatchEvent(new CustomEvent("yum:theme", { detail: theme }));
  }

  apply(current(), false);

  prefersDark.addEventListener("change", (event) => {
    if (!stored()) apply(event.matches ? "dark" : "light", false);
  });

  document.addEventListener("click", (event) => {
    const button = event.target.closest("[data-theme-toggle]");
    if (!button) return;
    apply(current() === "dark" ? "light" : "dark", true);
  });
})();
