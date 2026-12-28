const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const { test } = require("node:test");

const source = fs.readFileSync(path.join(__dirname, "../internal/pages/home/site_icons.go"), "utf8");
const script = source.slice(source.indexOf("`") + 1, source.lastIndexOf("`"));

function icon(host, options = {}) {
  const listeners = new Map();
  return {
    tagName: "IMG",
    isConnected: true,
    complete: !options.pending,
    naturalWidth: options.broken ? 0 : 24,
    loading: "lazy",
    src: options.nativeSrc,
    currentSrc: options.nativeSrc,
    top: options.top ?? 100,
    details: options.details,
    modal: options.modal,
    dataset: {
      ...(options.origin ? { siteIconOrigin: "1" } : {}),
      ...(options.direct ? { siteIconDirect: "1", siteIconFallbackSrc: "/assets/mdi/blackboard-bookmark.svg" } :
        options.nativeSrc ? (options.fallback ? { siteIconFallbackSrc: options.fallback } : {}) :
          { siteIconSrc: `/assets/site-icons?src=${encodeURIComponent(`https://${host}/favicon.ico`)}` })
    },
    hasAttribute(name) {
      return (name === "data-site-icon-src" && !options.nativeSrc) ||
        (name === "data-site-icon-direct" && !!this.dataset.siteIconDirect) ||
        (name === "data-site-icon-fallback-src" && !!this.dataset.siteIconFallbackSrc);
    },
    getAttribute(name) { return name === "src" ? this.src : null; },
    removeAttribute(name) { if (name === "data-site-icon-direct") delete this.dataset.siteIconDirect; },
    addEventListener(name, callback) {
      if (!listeners.has(name)) listeners.set(name, new Set());
      listeners.get(name).add(callback);
    },
    removeEventListener(name, callback) { listeners.get(name)?.delete(callback); },
    finishLoad() {
      this.complete = true;
      for (const callback of [...(listeners.get("load") || [])]) callback();
    },
    failLoad() {
      this.complete = true;
      this.naturalWidth = 0;
      for (const callback of [...(listeners.get("error") || [])]) callback();
    },
    closest(selector) {
      if (selector === "details") return this.details || null;
      if (selector === "details:not([open])") return this.details && !this.details.open ? this.details : null;
      if (selector === ".application-subdirectory-modal") return this.modal || null;
      return null;
    },
    getBoundingClientRect() {
      return { width: 24, height: 24, top: this.top, bottom: this.top + 24, left: 100, right: 124 };
    }
  };
}

function runtime(nodes, { observe = true, complete = false, idle = true, deferDecode = false, resources = [] } = {}) {
  const listeners = { window: new Map(), document: new Map() };
  const timers = new Map();
  const origins = [];
  const frames = [];
  const requests = [];
  let imageScans = 0;
  const repairedSources = new Set();
  const idleCallbacks = [];
  const decodes = [];
  let observer;
  function listen(surface, name, callback) {
    const callbacks = listeners[surface].get(name) || [];
    callbacks.push(callback);
    listeners[surface].set(name, callbacks);
  }
  function dispatch(surface, name, event = {}) {
    for (const callback of listeners[surface].get(name) || []) callback(event);
  }
  const fetch = (url, options) => {
    return new Promise((resolve) => requests.push({ url, options, resolve }));
  };
  const window = {
    fetch, URL, AbortController, ReadableStream, TextDecoder,
    innerHeight: 800, innerWidth: 1200,
    location: { href: "http://localhost/", origin: "http://localhost", hash: "" },
    localStorage: {
      getItem(key) { return repairedSources.has(key) ? "1" : null; },
      setItem(key) { repairedSources.add(key); }
    },
    performance: { getEntriesByName(name) { return resources.filter((resource) => resource.name === name); } },
    addEventListener: (name, callback) => listen("window", name, callback),
    setTimeout(callback, ms) { timers.set(callback, ms); return callback; },
    clearTimeout(callback) { timers.delete(callback); },
    requestAnimationFrame: (callback) => frames.push(callback)
  };
  if (idle) window.requestIdleCallback = (callback) => idleCallbacks.push(callback);
  if (observe) {
    window.IntersectionObserver = class {
      constructor(callback) { observer = this; this.callback = callback; this.nodes = new Set(); }
      observe(node) { this.nodes.add(node); }
      unobserve(node) { this.nodes.delete(node); }
      disconnect() { this.disconnected = true; this.nodes.clear(); }
      intersect(targets) { this.callback(targets.map((target) => ({ target, isIntersecting: true }))); }
    };
  }
  const document = {
    readyState: complete ? "complete" : "loading",
    querySelectorAll: (selector) => {
      if (selector === "[data-site-icon-src]") return nodes.filter((node) => node.hasAttribute("data-site-icon-src"));
      if (selector === "img[data-site-icon-fallback-src]") return nodes.filter((node) => node.hasAttribute("data-site-icon-fallback-src"));
      if (selector === "img") { imageScans++; return nodes; }
      if (selector === ".application-subdirectory-modal img,details img") return nodes.filter((node) => node.modal || node.details);
      return [];
    },
    addEventListener: (name, callback) => listen("document", name, callback)
  };
  class ProbeImage {
    removeAttribute(name) { if (name === "src") this.src = ""; }
    decode() {
      if (this.src.startsWith("https:")) return new Promise((resolve, reject) => origins.push({ image: this, resolve, reject }));
      return deferDecode ? new Promise((resolve) => decodes.push(resolve)) : Promise.resolve();
    }
  }
  vm.runInNewContext(script, {
    document, window, fetch, URL, Map, Set, Promise, Blob, Uint8Array, TextDecoder, atob,
    Image: ProbeImage
  });
  async function settle() {
    while (frames.length) frames.shift()();
    for (let i = 0; i < 20; i++) await Promise.resolve();
  }
  return {
    window, requests, dispatch, settle, origins,
    get imageScans() { return imageScans; },
    get repairedSources() { return repairedSources; },
    get observer() { return observer; },
    async advance(ms) {
      for (const [callback, delay] of [...timers]) {
        if (delay > ms) timers.set(callback, delay - ms);
        else if (timers.delete(callback)) callback();
      }
      await settle();
    },
    async idle() {
      const callback = idleCallbacks.shift();
      if (callback) callback();
      await this.advance(0);
    },
    async decodeAll() {
      while (decodes.length) decodes.shift()();
      await settle();
    },
    async completeRequest(index, responseRecords) {
      const request = requests[index];
      if (request.url === "/assets/site-icons/stream") {
        const records = (responseRecords ?? JSON.parse(request.options.body).sources.map((source) => ({
          source, contentType: "image/svg+xml",
          data: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"></svg>').toString("base64")
        }))).map(record => JSON.stringify(record)).join("\n") + "\n";
        let read = false;
        request.resolve({
          ok: true,
          body: { getReader: () => ({
            read: async () => {
              if (read) return { done: true };
              read = true;
              return { value: new TextEncoder().encode(records), done: false };
            },
            releaseLock() {}
          }) }
        });
      } else {
        request.resolve({ ok: false });
      }
      await settle();
    },
    start() {
      assert.equal(requests.length, 0);
      if (!complete) dispatch("document", "DOMContentLoaded");
    },
    sources() {
      return requests.filter((request) => request.options.body).flatMap((request) => JSON.parse(request.options.body).sources);
    }
  };
}

test("first screen starts at DOM ready even with a pending background", async () => {
  const run = runtime([icon("first.example"), icon("background", { nativeSrc: "/background", pending: true })]);
  run.start();
  await run.settle();
  assert.deepEqual(run.sources(), ["https://first.example/favicon.ico"]);
});

test("a failed record keeps its placeholder; only missing stream results need a GET", async () => {
  const failed = icon("failed.example");
  const missing = icon("missing.example");
  const run = runtime([failed, missing]);
  run.start();
  await run.settle();
  await run.completeRequest(0, [{ source: run.sources()[0] }]);
  assert.deepEqual(run.requests.slice(1).map(r => r.url), [missing.dataset.siteIconSrc]);
  assert.equal(failed.dataset.siteIconDone, undefined);
});

test("an origin can win a stalled visible stream without being overwritten", async () => {
  const first = icon("slow.sample.net", { origin: true });
  const copy = icon("slow.sample.net", { origin: true });
  const run = runtime([first, copy]);
  run.start();
  await run.settle();
  await run.advance(399);
  assert.equal(run.origins.length, 0);
  await run.advance(1);
  assert.equal(run.origins.length, 1);
  const probe = run.origins[0];
  assert.equal(probe.image.referrerPolicy, "no-referrer");
  assert.equal(probe.image.src, "https://slow.sample.net/favicon.ico");
  probe.resolve();
  await run.settle();
  assert.equal(first.src, probe.image.src);
  assert.equal(copy.src, first.src);
  await run.completeRequest(0);
  assert.equal(first.src, probe.image.src);
});

test("a proxy failure does not cancel an already running origin request", async () => {
  for (const direct of [false, true]) {
    const src = "/assets/site-icons?src=https%3A%2F%2Fslow.sample.net%2Ffavicon.ico";
    const item = icon("slow.sample.net", { origin: true, direct, nativeSrc: direct ? src : undefined, pending: direct });
    const run = runtime([item]);
    run.start();
    await run.settle();
    await run.advance(400);
    if (direct) item.failLoad();
    else await run.completeRequest(0, [{ source: run.sources()[0] }]);
    await run.settle();
    run.origins[0].resolve();
    await run.settle();
    assert.equal(item.src, "https://slow.sample.net/favicon.ico");
    assert.equal(run.requests.length, direct ? 0 : 1);
  }
});

test("a pending cached image also gets an origin race, even after its one-time repair", async () => {
  const src = "/assets/site-icons?src=https%3A%2F%2Fslow.sample.net%2Ffavicon.ico";
  const cached = icon("slow.sample.net", { origin: true, direct: true, nativeSrc: src, pending: true });
  const run = runtime([cached]);
  run.repairedSources.add(`superflare.site-icon.primary-favicon:${src}`);
  run.start();
  await run.settle();
  await run.advance(500);
  run.origins[0].resolve();
  await run.settle();
  assert.equal(cached.src, "https://slow.sample.net/favicon.ico");
  cached.finishLoad();
  await run.settle();
  assert.equal(run.requests.length, 0);
});

test("scrolling to a native favicon that already failed keeps the fallback without retrying", async () => {
  const item = icon("slow.sample.net", {
    origin: true, direct: true, pending: true, top: 2000,
    nativeSrc: "/assets/site-icons?src=https%3A%2F%2Fslow.sample.net%2Ffavicon.ico"
  });
  const run = runtime([item]);
  run.start();
  item.failLoad();
  item.top = 100;
  run.observer.intersect([item]);
  await run.settle();
  await run.advance(500);
  assert.equal(item.src, item.dataset.siteIconFallbackSrc);
  assert.equal(run.requests.length, 0);
  assert.equal(run.origins.length, 0);
});

test("fast, hidden, unapproved and abandoned icons never start origin requests", async () => {
  const run = runtime([icon("a.sample.net", { origin: true }), icon("b.sample.net", { origin: true, details: { open: false } })]);
  run.start();
  await run.settle();
  await run.completeRequest(0);
  await run.idle();
  await run.advance(1000);
  assert.equal(run.origins.length, 0);
  const other = runtime([
    icon("private.sample.net"),
    icon("private.sample.net", { origin: true, details: { open: false } }),
    icon("c.sample.net", { origin: true, top: 850 })
  ]);
  other.start();
  await other.settle();
  await other.advance(1000);
  assert.equal(other.origins.length, 0);
  const failure = runtime([icon("failed.sample.net", { origin: true })]);
  failure.start();
  await failure.settle();
  await failure.completeRequest(0, [{ source: failure.sources()[0] }]);
  await failure.advance(500);
  assert.equal(failure.origins.length, 0);
  const leaving = runtime([icon("left.sample.net", { origin: true })]);
  leaving.start();
  await leaving.settle();
  leaving.dispatch("window", "pagehide");
  await leaving.advance(1000);
  assert.equal(leaving.origins.length, 0);
});

test("failed or slower origins never replace a working proxy image", async () => {
  for (const failed of [true, false]) {
    const item = icon("a.sample.net", { origin: true });
    const run = runtime([item]);
    run.start();
    await run.settle();
    await run.advance(500);
    if (failed) run.origins[0].reject(new Error("bad icon"));
    await run.completeRequest(0);
    run.origins[0].resolve();
    await run.settle();
    assert.match(item.src, /^blob:/);
  }
});

test("hidden native images share the eight-icon budget and wait for completion", async () => {
  const details = { open: false };
  const children = Array.from({ length: 9 }, (_, i) => icon("cdn", { details, nativeSrc: `https://cdn.example/${i}.png`, pending: true }));
  const run = runtime([icon("stream.example", { details }), ...children]);
  run.start();
  await run.idle();
  assert.equal(run.sources().length, 1);
  await run.completeRequest(0);
  await run.idle();
  assert.equal(children.filter(child => child.loading === "eager").length, 7);
  children.slice(0, 7).forEach(child => child.finishLoad());
  await run.idle();
  await run.idle();
  assert.ok(children.every(child => child.loading === "eager"));
});

test("explicit image icons fall back before and after script startup without favicon requests", async () => {
  const fallback = "/assets/mdi/blackboard-bookmark.svg";
  const broken = icon("broken.example", { nativeSrc: "https://broken.example/icon.png", fallback, broken: true });
  const pending = icon("pending.example", { nativeSrc: "https://pending.example/icon.png", fallback, pending: true });
  const healthy = icon("healthy.example", { nativeSrc: "https://healthy.example/icon.png", fallback });
  const run = runtime([broken, pending, healthy]);
  run.start();
  await run.settle();
  assert.equal(broken.src, fallback);
  assert.equal(pending.src, "https://pending.example/icon.png");
  pending.failLoad();
  assert.equal(pending.src, fallback);
  assert.equal(pending.dataset.siteIconFallbackDone, "1");
  assert.equal(healthy.src, "https://healthy.example/icon.png");
  pending.src = "replacement.svg";
  pending.failLoad();
  assert.equal(pending.src, "replacement.svg", "fallback must only run once");
  assert.equal(run.requests.length, 0);
});

test("icons wait for visibility and open directories, deduplicate, and abort on navigation", async () => {
  const details = { open: false };
  const modal = { id: "application-subdir-modal-0" };
  const visible = icon("visible.example");
  const duplicate = icon("visible.example", { details });
  const folded = icon("folded.example", { details });
  const popup = icon("popup.example", { modal });
  const below = icon("below.example", { top: 2000 });
  const run = runtime([visible, duplicate, folded, popup, below]);
  run.start();
  assert.equal(run.requests.length, 0);
  run.observer.intersect([visible, duplicate, folded, popup]);
  await run.settle();
  assert.deepEqual(run.sources(), ["https://visible.example/favicon.ico"]);
  details.open = true;
  run.dispatch("document", "toggle");
  await run.settle();
  assert.deepEqual(run.sources(), ["https://visible.example/favicon.ico", "https://folded.example/favicon.ico"]);
  run.window.location.hash = `#${modal.id}`;
  run.dispatch("window", "hashchange");
  await run.settle();
  assert.equal(run.sources().at(-1), "https://popup.example/favicon.ico");
  run.observer.intersect([below]);
  await run.settle();
  assert.equal(run.sources().at(-1), "https://below.example/favicon.ico");
  assert.equal(run.sources().filter((source) => source.includes("visible.example")).length, 1);
  run.dispatch("window", "pagehide", { persisted: true });
  assert.equal(run.requests[0].options.signal.aborted, false);
  run.dispatch("window", "pagehide", { persisted: false });
  assert.equal(run.requests[0].options.signal.aborted, true);
  assert.equal(run.observer.disconnected, true);
});

test("IntersectionObserver handles scrolling without rescanning every image", async () => {
  const first = icon("first.example");
  const next = icon("next.example", { top: 2000 });
  const run = runtime([first, next]);
  run.start();
  const initialImageScans = run.imageScans;
  run.dispatch("window", "scroll");
  await run.settle();
  assert.equal(run.imageScans, initialImageScans);
  run.observer.intersect([next]);
  await run.settle();
  assert.equal(run.sources().at(-1), "https://next.example/favicon.ico");
});

test("fresh direct favicon loads skip the browser-cache repair request", async () => {
  const src = "http://localhost/assets/site-icons?src=https%3A%2F%2Fcached.example%2Ffavicon.ico";
  const direct = icon("cached.example", { direct: true, nativeSrc: src });
  const run = runtime([direct], { resources: [{ name: src, transferSize: 312 }] });
  run.start();
  await run.settle();
  assert.equal(run.requests.length, 0);
  assert.equal(run.repairedSources.has(`superflare.site-icon.primary-favicon:${src}`), true);
});

test("cached direct favicon loads still receive the one-time repair request", async () => {
  const src = "http://localhost/assets/site-icons?src=https%3A%2F%2Fcached.example%2Ffavicon.ico";
  const direct = icon("cached.example", { direct: true, nativeSrc: src });
  const run = runtime([direct], { resources: [{ name: src, transferSize: 0 }] });
  run.start();
  await run.settle();
  assert.equal(run.requests.length, 1);
  assert.equal(run.requests[0].url, src);
});

test("pending direct favicons finish their native load before deciding to repair", async () => {
  const src = "http://localhost/assets/site-icons?src=https%3A%2F%2Fpending.example%2Ffavicon.ico";
  for (const transferSize of [312, 0]) {
    const direct = icon("pending.example", { direct: true, nativeSrc: src, pending: true });
    const resources = [];
    const run = runtime([direct], { resources });
    run.start();
    await run.settle();
    assert.equal(run.requests.length, 0, "a pending native load must not race a second request");
    resources.push({ name: src, transferSize });
    direct.finishLoad();
    await run.settle();
    assert.equal(run.requests.length, transferSize ? 0 : 1);
    if (!transferSize) assert.equal(run.requests[0].url, src);
  }
});

test("already-loaded pages without IntersectionObserver scan only nearby open icons", async () => {
  const details = { open: false };
  const visible = icon("visible.example");
  const below = icon("below.example", { top: 2000 });
  const folded = icon("folded.example", { details });
  const run = runtime([visible, below, folded], { observe: false, complete: true });
  run.start();
  await run.settle();
  assert.deepEqual(run.sources(), ["https://visible.example/favicon.ico"]);
  below.top = 300;
  run.dispatch("window", "scroll");
  await run.settle();
  assert.equal(run.sources().at(-1), "https://below.example/favicon.ico");
  details.open = true;
  run.dispatch("document", "toggle");
  await run.settle();
  assert.equal(run.sources().at(-1), "https://folded.example/favicon.ico");
});

test("closed submenu icons prefetch in low-priority batches after foreground decoding", async () => {
  const modal = { id: "application-subdir-modal-0" };
  const primary = icon("primary.example");
  const duplicate = icon("primary.example", { modal });
  const children = Array.from({ length: 10 }, (_, i) => icon(`child-${i}.example`, { modal }));
  const run = runtime([primary, duplicate, ...children], { deferDecode: true });
  run.start();
  await run.settle();
  assert.deepEqual(run.sources(), ["https://primary.example/favicon.ico"]);
  assert.equal(run.requests[0].options.priority, "auto");
  await run.idle();
  assert.equal(run.requests.length, 1, "prefetch must wait for the primary request");
  await run.completeRequest(0);
  await run.idle();
  assert.equal(run.requests.length, 1, "prefetch must also wait for image decoding");
  await run.decodeAll();
  assert.equal(duplicate.dataset.siteIconDone, "1", "a shared source also fills the hidden copy");
  await run.idle();
  assert.deepEqual(JSON.parse(run.requests[1].options.body).sources, children.slice(0, 8).map((_, i) => `https://child-${i}.example/favicon.ico`));
  assert.equal(run.requests[1].options.priority, "low");
  await run.idle();
  assert.equal(run.requests.length, 2, "only one background batch may be active");
  await run.completeRequest(1);
  await run.decodeAll();
  await run.idle();
  assert.deepEqual(JSON.parse(run.requests[2].options.body).sources, [
    "https://child-8.example/favicon.ico", "https://child-9.example/favicon.ico"
  ]);
  await run.completeRequest(2);
  await run.decodeAll();
  assert.ok(children.every((child) => child.dataset.siteIconDone === "1" && child.loading === "eager"));
  assert.equal(run.window.location.hash, "", "prefetch must not open the menu");
  assert.equal(run.sources().filter((source) => source.includes("primary.example")).length, 1);
});

test("native submenu images preload after primary images, with the idle timer fallback", async () => {
  const details = { open: false };
  const primary = icon("primary.example", { nativeSrc: "https://primary.example/icon.png", pending: true });
  const child = icon("child.example", { details, nativeSrc: "https://child.example/icon.png", pending: true });
  const run = runtime([primary, child], { idle: false });
  run.start();
  await run.settle();
  run.observer.intersect([primary]);
  await run.settle();
  await run.idle();
  assert.equal(child.loading, "lazy", "the primary image takes precedence");
  primary.finishLoad();
  await run.settle();
  await run.idle();
  assert.equal(child.loading, "eager");
  assert.equal(child.fetchPriority, "low");
  assert.equal(run.requests.length, 0, "native images do not need a favicon request");
  assert.equal(details.open, false);
});

test("opening a menu loads its icons immediately while background work waits", async () => {
  const modal = { id: "application-subdir-modal-0" };
  const primary = icon("primary.example");
  const child = icon("child.example", { modal });
  const run = runtime([primary, child]);
  run.start();
  await run.settle();
  run.window.location.hash = `#${modal.id}`;
  run.dispatch("window", "hashchange");
  await run.settle();
  assert.deepEqual(run.sources(), ["https://primary.example/favicon.ico", "https://child.example/favicon.ico"]);
  assert.equal(run.requests[1].options.priority, "auto");
  await run.completeRequest(0);
  await run.completeRequest(1);
  await run.idle();
  assert.equal(run.requests.length, 2, "prefetch must not reload an opened menu");
});
