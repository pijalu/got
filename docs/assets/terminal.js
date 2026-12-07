// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later
// Copy only recorded argv text. Decorative prompts and captured output never enter the clipboard.
(() => {
  "use strict";

  async function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return;
    }
    const scratch = document.createElement("textarea");
    scratch.value = text;
    scratch.setAttribute("readonly", "");
    scratch.style.position = "fixed";
    scratch.style.opacity = "0";
    document.body.appendChild(scratch);
    scratch.select();
    const copied = document.execCommand("copy");
    scratch.remove();
    if (!copied) throw new Error("copy command was refused");
  }

  document.querySelectorAll("[data-terminal-copy]").forEach((button) => {
    button.addEventListener("click", async () => {
      const terminal = button.closest(".terminal");
      const status = terminal.querySelector(".terminal-copy-status");
      const commands = terminal.querySelectorAll(".terminal-command-text");
      const command = Array.from(commands, (line) => line.textContent).join("\n");
      try {
        await copyText(command);
        button.textContent = "Copied";
        status.textContent = "Command copied without prompt or output.";
      } catch {
        button.textContent = "Copy failed";
        status.textContent = "Clipboard unavailable; focus the terminal and select the command.";
      }
      window.setTimeout(() => { button.textContent = "Copy command"; }, 2000);
    });
  });

  // Repository-context tabs (bugs.md item 12): the markup ships every panel
  // visible so a no-JavaScript visit reads both variants. With JavaScript,
  // the first tab is selected, inactive panels leave the tab order and the
  // render, and Arrow/Home/End move a roving tabindex per the tab pattern.
  document.querySelectorAll("[data-tabs]").forEach((container) => {
    const tabs = Array.from(container.querySelectorAll("[role='tab']"));
    const panels = Array.from(container.querySelectorAll("[role='tabpanel']"));
    if (tabs.length === 0 || tabs.length !== panels.length) return;
    let current = Math.max(0, tabs.findIndex((tab) => tab.getAttribute("aria-selected") === "true"));
    const apply = (focus) => {
      tabs.forEach((tab, index) => {
        const selected = index === current;
        tab.setAttribute("aria-selected", selected ? "true" : "false");
        tab.setAttribute("tabindex", selected ? "0" : "-1");
        panels[index].hidden = !selected;
      });
      if (focus) tabs[current].focus();
    };
    tabs.forEach((tab, index) => {
      tab.addEventListener("click", () => {
        current = index;
        apply(false);
      });
      tab.addEventListener("keydown", (event) => {
        const last = tabs.length - 1;
        let next = null;
        if (event.key === "ArrowRight" || event.key === "ArrowDown") next = current === last ? 0 : current + 1;
        if (event.key === "ArrowLeft" || event.key === "ArrowUp") next = current === 0 ? last : current - 1;
        if (event.key === "Home") next = 0;
        if (event.key === "End") next = last;
        if (next === null) return;
        event.preventDefault();
        current = next;
        apply(true);
      });
    });
    apply(false);
  });

  // Landing topic disclosure: the markup ships expanded so a no-JavaScript
  // visit still gets the whole topic tree; with JavaScript, narrow viewports
  // start collapsed and the button (keyboard operable) toggles aria-expanded.
  const topicsToggle = document.querySelector(".topics-toggle");
  if (topicsToggle) {
    const topicsList = document.getElementById(topicsToggle.getAttribute("aria-controls"));
    if (topicsList) {
      const narrowViewport = window.matchMedia("(max-width: 48rem)");
      const applyTopicsState = () => {
        const expanded = topicsToggle.getAttribute("aria-expanded") === "true";
        topicsList.hidden = !expanded && narrowViewport.matches;
        if (!narrowViewport.matches) {
          topicsList.hidden = false;
        }
      };
      topicsToggle.addEventListener("click", () => {
        const expanded = topicsToggle.getAttribute("aria-expanded") === "true";
        topicsToggle.setAttribute("aria-expanded", expanded ? "false" : "true");
        applyTopicsState();
      });
      if (narrowViewport.matches) {
        topicsToggle.setAttribute("aria-expanded", "false");
      }
      applyTopicsState();
      narrowViewport.addEventListener("change", applyTopicsState);
    }
  }
  // Documentation sidebar: git-scm.com's mobile off-canvas pattern with
  // native buttons, explicit accessibility state, and inert closed links.
  const sidebarToggle = document.querySelector(".sidebar-toggle");
  const sidebar = document.getElementById("documentation-sidebar");
  const sidebarClose = document.querySelector(".sidebar-close");
  const sidebarBackdrop = document.querySelector(".sidebar-backdrop");
  if (sidebarToggle && sidebar && sidebarClose && sidebarBackdrop) {
    const narrowViewport = window.matchMedia("(max-width: 64rem)");
    const focusableSelector = "a[href], button:not([disabled]), [tabindex]:not([tabindex='-1'])";
    let open = false;
    let returnFocus = null;

    const applySidebarState = (restoreFocus) => {
      sidebarToggle.setAttribute("aria-expanded", narrowViewport.matches ? String(open) : "true");
      sidebar.classList.toggle("is-open", open);
      sidebarBackdrop.hidden = !open;
      document.body.classList.toggle("sidebar-open", open);
      if (narrowViewport.matches) {
        sidebar.inert = !open;
        if (open) sidebar.removeAttribute("aria-hidden");
        else sidebar.setAttribute("aria-hidden", "true");
      } else {
        sidebar.inert = false;
        sidebar.removeAttribute("aria-hidden");
      }
      if (open) {
        sidebarClose.focus();
      } else if (restoreFocus && returnFocus && narrowViewport.matches) {
        returnFocus.focus();
      }
    };
    const closeSidebar = (restoreFocus) => {
      open = false;
      applySidebarState(restoreFocus);
    };
    sidebarToggle.addEventListener("click", () => {
      if (!open) returnFocus = document.activeElement;
      open = !open;
      applySidebarState(false);
    });
    sidebarClose.addEventListener("click", () => closeSidebar(true));
    sidebarBackdrop.addEventListener("click", () => closeSidebar(true));
    sidebar.querySelectorAll("a[href]").forEach((link) => {
      link.addEventListener("click", () => {
        if (narrowViewport.matches) closeSidebar(false);
      });
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && open) {
        event.preventDefault();
        closeSidebar(true);
        return;
      }
      if (event.key !== "Tab" || !open) return;
      const focusable = Array.from(sidebar.querySelectorAll(focusableSelector))
        .filter((element) => !element.inert && element.getClientRects().length > 0);
      if (focusable.length === 0) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    });
    narrowViewport.addEventListener("change", () => closeSidebar(false));
    closeSidebar(false);
  }
})();
