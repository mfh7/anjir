// R3.1 Task 7 fix 1 (review 1 B4): the rail's fit is measured after render and re-measured when its
// own content changes (a ResizeObserver on the rail's inner block) as well as on a window resize. The
// trigger is a plain function taking the element, the measure callback, the window and the observer
// constructor, so a node test drives it with fakes: no browser, no global.
import { test } from "node:test";
import assert from "node:assert/strict";
import { watchRailFit, type RailFitObserver } from "../src/rail-fit.ts";

function fakeWindow() {
  const listeners = new Map<string, Set<() => void>>();
  return {
    listeners,
    addEventListener: (type: string, fn: () => void) => {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type)?.add(fn);
    },
    removeEventListener: (type: string, fn: () => void) => {
      listeners.get(type)?.delete(fn);
    },
    fire: (type: string) => {
      for (const fn of [...(listeners.get(type) ?? [])]) fn();
    },
    count: (type: string) => listeners.get(type)?.size ?? 0,
  };
}

function fakeObserver() {
  const observed: unknown[] = [];
  const live = new Set<() => void>();
  let disconnects = 0;
  class Observer implements RailFitObserver {
    private readonly cb: () => void;
    private connected = true;
    constructor(cb: () => void) {
      this.cb = cb;
      live.add(cb);
    }
    observe(el: unknown): void {
      observed.push(el);
    }
    disconnect(): void {
      disconnects += 1;
      this.connected = false;
      live.delete(this.cb);
    }
  }
  return {
    ctor: Observer,
    observed,
    get disconnects() {
      return disconnects;
    },
    // like a real ResizeObserver, a disconnected one calls nothing back
    notice: () => [...live].forEach((cb) => cb()),
  };
}

test("the rail is measured at once, on a content resize and on a window resize", () => {
  const win = fakeWindow();
  const obs = fakeObserver();
  const el = { height: 400 };
  let measured = 0;
  const stop = watchRailFit(el, () => { measured += 1; }, win, obs.ctor);
  // after render, once
  assert.equal(measured, 1);
  // the observer watches the rail's own block, so content that grows or shrinks re-measures
  assert.deepEqual(obs.observed, [el]);
  obs.notice();
  assert.equal(measured, 2, "a content change re-measures");
  // and the window resize still does too
  win.fire("resize");
  assert.equal(measured, 3, "a window resize re-measures");
  // cleanup removes both triggers
  stop();
  assert.equal(win.count("resize"), 0, "the resize listener is removed");
  assert.equal(obs.disconnects, 1, "the observer is disconnected");
  obs.notice();
  win.fire("resize");
  assert.equal(measured, 3, "nothing measures after cleanup");
});

test("a host without ResizeObserver still measures once and on resize", () => {
  const win = fakeWindow();
  let measured = 0;
  const stop = watchRailFit({}, () => { measured += 1; }, win, undefined);
  assert.equal(measured, 1);
  win.fire("resize");
  assert.equal(measured, 2);
  stop();
  assert.equal(win.count("resize"), 0);
});

test("a measured rail that does not fit stops being sticky", async () => {
  // the pure rule the measure callback feeds (panel.test.ts pins railFits itself)
  const { railFits } = await import("../src/region-state.ts");
  assert.equal(railFits(700, 800), true);
  assert.equal(railFits(1400, 800), false);
});
