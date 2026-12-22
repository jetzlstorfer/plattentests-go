import test from "node:test";
import assert from "node:assert/strict";
import { setImmediate } from "node:timers/promises";
import { fileURLToPath } from "node:url";
import { runInNewContext } from "node:vm";
import { build } from "esbuild";

class Element {
  children = [];
  dataset = {};
  listeners = {};
  classList = { add() {} };
  textContent = "";

  constructor(tagName) {
    this.tagName = tagName;
  }

  append(...children) { this.children.push(...children); }
  replaceChildren(...children) { this.children = children; }
  get lastElementChild() { return this.children.at(-1); }
  addEventListener(type, handler) { this.listeners[type] = handler; }
  setAttribute() {}
  focus() {}

  find(predicate) {
    if (predicate(this)) return this;
    for (const child of this.children) {
      const match = child.find(predicate);
      if (match) return match;
    }
  }
}

test("archive results survive record navigation and Back, but clear when the query changes", async () => {
  const { outputFiles } = await build({
    entryPoints: [fileURLToPath(new URL("../js/app.js", import.meta.url))],
    bundle: true,
    write: false,
    format: "iife"
  });
  const root = new Element("main");
  for (const id of ["page-content", "playlist-controls", "spotify-preview", "status-label",
    "sync-menu", "sync-details", "sync-now", "refresh-content", "app"]) {
    const element = new Element("div");
    element.id = id;
    root.append(element);
  }
  const meta = new Element("meta");
  const document = {
    documentElement: new Element("html"),
    querySelector: (selector) => selector.startsWith("#")
      ? root.find((element) => element.id === selector.slice(1)) : meta,
    querySelectorAll: () => [],
    createElement: (tag) => new Element(tag),
    addEventListener() {}
  };
  const location = { hash: "#search", href: "https://example.test/#search" };
  const listeners = {};
  let archiveRequests = 0;
  let snapshotRequests = 0;
  const record = {
    Band: "Archive artist", Recordname: "Archive album",
    Link: "https://www.plattentests.de/rezi.php?show=123", Tracks: []
  };
  runInNewContext(outputFiles[0].text, {
    document, location, navigator: { onLine: true },
    window: {
      addEventListener: (type, handler) => { listeners[type] = handler; },
      scrollTo() {}, scrollY: 0
    },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    localStorage: { getItem: () => null },
    URL, URLSearchParams, AbortController, setTimeout, clearTimeout, console,
    fetch: async (url) => {
      if (url === "/api/snapshots/current") {
        snapshotRequests++;
        return { ok: false, status: 503 };
      }
      if (!url.startsWith("/api/search?")) return { ok: false, status: 503 };
      archiveRequests++;
      return {
        ok: true, headers: { get: () => "application/json" },
        json: async () => [record]
      };
    }
  });
  await setImmediate();
  const find = (predicate) => root.find(predicate);
  const input = () => find((element) => element.id === "record-search");
  const results = () => find((element) => element.id === "search-results");
  input().value = "Archive";
  input().listeners.input();
  find((element) => element.tagName === "form").listeners.submit({ preventDefault() {} });
  await setImmediate();
  assert.equal(results().children[0].textContent, "1 archive results");
  const link = results().find((element) => element.href?.startsWith("#record?"));
  link.listeners.click();
  location.hash = link.href;
  listeners.hashchange();
  assert.ok(find((element) => element.tagName === "h1" && element.textContent === "Archive album"));
  location.hash = "#search";
  listeners.hashchange();
  assert.equal(input().value, "Archive");
  assert.equal(results().children[0].textContent, "1 archive results");
  assert.equal(archiveRequests, 1);
  input().value = "Something else";
  input().listeners.input();
  assert.equal(results().children[0].textContent, "0 saved highlights");
  const refreshButton = find((element) => element.id === "refresh-content");
  assert.equal(refreshButton.textContent, "Refresh content");
  while (snapshotRequests === 0 || refreshButton.disabled) await setImmediate();
  const previousSnapshotRequests = snapshotRequests;
  refreshButton.listeners.click();
  while (refreshButton.disabled) await setImmediate();
  assert.equal(snapshotRequests, previousSnapshotRequests + 1);
});
