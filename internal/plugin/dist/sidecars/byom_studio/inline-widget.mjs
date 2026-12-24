// Optional inline widget for Elivagar AGY.
//
// Antigravity has no public API for UI above the chat input, so this attaches to the
// renderer debugging endpoint that is already running (the one opened by a debug
// launcher such as agy-context-dashboard's). It is attach-only: it never launches or
// restarts Antigravity, never patches app.asar, and owns a single shadow-DOM host with
// its own id/style so it can coexist with other widget plugins. Data is strictly
// Élivagar-only and is pushed from the gateway; the page script performs no network I/O.

import { readFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';

const HOST_ID = 'elivagar-agy-inline-widget';

function profileDir() {
  if (process.env.ELIVAGAR_AGY_PROFILE) return process.env.ELIVAGAR_AGY_PROFILE;
  if (process.platform === 'win32') {
    return join(process.env.APPDATA || join(homedir(), 'AppData', 'Roaming'), 'Antigravity');
  }
  if (process.platform === 'darwin') {
    return join(homedir(), 'Library', 'Application Support', 'Antigravity');
  }
  return join(process.env.XDG_CONFIG_HOME || join(homedir(), '.config'), 'Antigravity');
}

async function debugPort() {
  try {
    const text = await readFile(join(profileDir(), 'DevToolsActivePort'), 'utf8');
    const port = Number(text.split(/\r?\n/)[0]);
    return Number.isInteger(port) && port > 0 && port < 65536 ? port : 0;
  } catch {
    return 0;
  }
}

async function fetchJson(url, timeoutMs = 2500) {
  const res = await fetch(url, { signal: AbortSignal.timeout(timeoutMs) });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

function validPageTarget(target, port) {
  try {
    if (!target || target.type !== 'page') return false;
    const page = new URL(target.url);
    const ws = new URL(target.webSocketDebuggerUrl);
    const loop = (h) => h === '127.0.0.1' || h === 'localhost' || h === '::1';
    return (page.protocol === 'http:' || page.protocol === 'https:') && loop(page.hostname)
      && ws.protocol === 'ws:' && loop(ws.hostname) && Number(ws.port) === port;
  } catch {
    return false;
  }
}

class Cdp {
  constructor(url) {
    this.url = url;
    this.ws = null;
    this.nextId = 0;
    this.pending = new Map();
    this.closed = true;
  }

  open(timeoutMs = 4000) {
    if (typeof globalThis.WebSocket !== 'function') {
      return Promise.reject(new Error('WebSocket unavailable in this Node runtime'));
    }
    return new Promise((resolve, reject) => {
      let settled = false;
      const ws = new WebSocket(this.url);
      this.ws = ws;
      const timer = setTimeout(() => {
        if (settled) return;
        settled = true;
        try { ws.close(); } catch {}
        reject(new Error('CDP connect timeout'));
      }, timeoutMs);
      ws.addEventListener('open', () => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        this.closed = false;
        resolve();
      });
      ws.addEventListener('message', (event) => {
        let msg;
        try { msg = JSON.parse(String(event.data)); } catch { return; }
        if (!msg.id) return;
        const item = this.pending.get(msg.id);
        if (!item) return;
        this.pending.delete(msg.id);
        clearTimeout(item.timer);
        if (msg.error) item.reject(new Error(`CDP error ${msg.error.code || ''}`));
        else item.resolve(msg.result || {});
      });
      ws.addEventListener('close', () => { this.fail(); });
      ws.addEventListener('error', () => {
        if (!settled) {
          settled = true;
          clearTimeout(timer);
          this.fail();
          reject(new Error('CDP connect failed'));
        }
      });
    });
  }

  fail() {
    this.closed = true;
    for (const item of this.pending.values()) {
      clearTimeout(item.timer);
      item.reject(new Error('CDP disconnected'));
    }
    this.pending.clear();
  }

  send(method, params = {}, timeoutMs = 5000) {
    if (this.closed || !this.ws || this.ws.readyState !== 1) {
      return Promise.reject(new Error('CDP closed'));
    }
    const id = ++this.nextId;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error('CDP command timeout'));
      }, timeoutMs);
      this.pending.set(id, { resolve, reject, timer });
      try {
        this.ws.send(JSON.stringify({ id, method, params }));
      } catch (err) {
        clearTimeout(timer);
        this.pending.delete(id);
        reject(err);
      }
    });
  }

  close() {
    this.fail();
    try { this.ws?.close(); } catch {}
    this.ws = null;
  }
}

/**
 * Runs inside the Antigravity renderer. It mounts one fixed host shadow DOM above the
 * chat input, positions itself against the visible composer, and leaves every host node
 * untouched. It renders only the Élivagar data pushed via `__elivagarAgyInline.update`.
 */
function pageBootstrap() {
  const HOST_ID = 'elivagar-agy-inline-widget';
  if (window.__elivagarAgyInlineInstalled) {
    window.__elivagarAgyInline?.place?.();
    return;
  }
  window.__elivagarAgyInlineInstalled = true;
  let host = null;
  let shadow = null;
  let bar = null;
  let chips = null;
  let detail = null;
  let expanded = false;
  let latest = null;
  let placeTimer = null;

  function ensureHost() {
    if (host && host.isConnected) return;
    host = document.createElement('div');
    host.id = HOST_ID;
    host.setAttribute('data-elivagar-agy', '1');
    host.style.cssText = 'position:fixed;z-index:2147483000;pointer-events:auto;display:none;';
    shadow = host.attachShadow({ mode: 'open' });
    const style = document.createElement('style');
    style.textContent = `
      .bar { font: 12px/1.35 ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
             display:flex; flex-wrap:wrap; align-items:center; gap:6px 8px; padding:6px 10px;
             border-radius:10px; border:1px solid light-dark(rgba(15,23,42,.14), rgba(255,255,255,.14));
             background:light-dark(rgba(255,255,255,.94), rgba(17,24,39,.92));
             color:light-dark(#0f172a, #f1f5f9); box-shadow:0 4px 18px rgba(0,0,0,.14);
             backdrop-filter:blur(10px); cursor:pointer; user-select:none; box-sizing:border-box; }
      .brand { font-weight:700; letter-spacing:.01em; display:inline-flex; align-items:center; gap:5px; }
      .dot { width:7px; height:7px; border-radius:999px; background:#22c55e; display:inline-block; }
      .dot.idle { background:#94a3b8; }
      .dot.warn { background:#f59e0b; }
      .chip { padding:1px 7px; border-radius:999px; background:light-dark(rgba(15,23,42,.06), rgba(255,255,255,.08));
              white-space:nowrap; font-variant-numeric:tabular-nums; }
      .muted { color:light-dark(#64748b, #94a3b8); }
      .warn { color:#b45309; }
      .detail { display:none; width:100%; padding-top:5px; border-top:1px solid light-dark(rgba(15,23,42,.1), rgba(255,255,255,.1));
                color:light-dark(#475569, #cbd5e1); font-size:11px; }
      .bar.open .detail { display:block; }
    `;
    bar = document.createElement('div');
    bar.className = 'bar';
    const brand = document.createElement('span');
    brand.className = 'brand';
    const dot = document.createElement('i');
    dot.className = 'dot';
    const brandText = document.createElement('span');
    brandText.textContent = 'Elivagar AGY';
    brand.appendChild(dot);
    brand.appendChild(brandText);
    chips = document.createElement('span');
    chips.style.cssText = 'display:inline-flex;flex-wrap:wrap;gap:5px 6px;align-items:center;';
    detail = document.createElement('span');
    detail.className = 'detail';
    bar.appendChild(brand);
    bar.appendChild(chips);
    bar.appendChild(detail);
    bar.addEventListener('click', () => { expanded = !expanded; bar.classList.toggle('open', expanded); render(); });
    shadow.appendChild(style);
    shadow.appendChild(bar);
    document.body.appendChild(host);
  }

  function chip(text, cls) {
    const el = document.createElement('span');
    el.className = 'chip' + (cls ? ' ' + cls : '');
    el.textContent = text;
    return el;
  }

  function fmtRp(micros) {
    const n = Number(micros || 0) / 1e6;
    if (!isFinite(n)) return '—';
    return 'Rp ' + Math.round(n).toLocaleString('id-ID');
  }

  function fmtTok(n) {
    const v = Number(n || 0);
    if (v >= 1e9) return (v / 1e9).toFixed(2) + 'B';
    if (v >= 1e6) return (v / 1e6).toFixed(2) + 'M';
    if (v >= 1e3) return (v / 1e3).toFixed(1) + 'K';
    return String(Math.round(v));
  }

  function shortModel(id) {
    const value = String(id || '').replace(/^.*\//, '');
    return value.length > 26 ? value.slice(0, 24) + '…' : value;
  }

  function findComposer() {
    const boxes = Array.from(document.querySelectorAll('[data-testid="agent-input-box"]')).filter((el) => {
      const rect = el.getBoundingClientRect();
      const css = getComputedStyle(el);
      return rect.width > 200 && rect.height > 28 && css.display !== 'none' && css.visibility !== 'hidden';
    });
    if (!boxes.length) return null;
    return boxes.find((el) => el.contains(document.activeElement)) || boxes[0];
  }

  function place() {
    if (!host || !host.isConnected) return;
    const composer = findComposer();
    if (!composer) {
      host.style.display = 'none';
      return;
    }
    host.style.display = 'block';
    const rect = composer.getBoundingClientRect();
    const width = Math.max(260, Math.min(rect.width, window.innerWidth - 24));
    host.style.width = width + 'px';
    host.style.left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8)) + 'px';
    const height = host.offsetHeight || 34;
    // Anchor underneath the composer (below the chat box) instead of above it, so the
    // widget never covers the conversation transcript. If the companion dashboard
    // (agy-context-dashboard) already sits below the composer, stack underneath it.
    let top = rect.bottom + 8;
    const other = document.getElementById('ag-pulse-status-bar')
      || document.querySelector('[data-ag-pulse-turn-footer]');
    if (other) {
      const o = other.getBoundingClientRect();
      if (o.width > 0 && o.height > 0 && o.top >= rect.bottom - 4) {
        top = Math.max(top, o.bottom + 6);
      }
    }
    // If there is no room below, fall back to just above the composer (never above the
    // companion dashboard, and never far up over the chat).
    if (top + height > window.innerHeight - 8) {
      top = rect.top - height - 8;
    }
    host.style.top = Math.max(8, Math.min(top, window.innerHeight - height - 8)) + 'px';
  }

  function render() {
    if (!latest) return;
    ensureHost();
    const data = latest;
    const dot = shadow.querySelector('.dot');
    chips.textContent = '';
    detail.textContent = '';
    if (!data.connected) {
      dot.className = 'dot idle';
      chips.appendChild(chip('belum terhubung · buka panel Elivagar AGY untuk Connect', 'muted'));
      detail.textContent = 'Widget ini hanya membaca akun/API key Élivagar.';
      place();
      return;
    }
    const account = data.account || {};
    const stats = data.stats || {};
    const accountError = account.error || '';
    dot.className = 'dot ' + (accountError ? 'warn' : 'live');
    if (account.balance_micros != null) {
      chips.appendChild(chip('Saldo ' + fmtRp(account.balance_micros)));
    } else {
      chips.appendChild(chip('Saldo —', 'muted'));
    }
    if (accountError === 'unauthorized') {
      chips.appendChild(chip('monitor akun perlu reconnect', 'warn'));
    } else if (accountError) {
      chips.appendChild(chip('akun offline', 'warn'));
    }
    chips.appendChild(chip('cache ' + Number(stats.cache_hit_pct || 0).toFixed(1) + '%'));
    chips.appendChild(chip(fmtTok(Number(stats.input_tokens || 0) + Number(stats.output_tokens || 0)) + ' tok'));
    if (data.last && data.last.model) {
      chips.appendChild(chip(shortModel(data.last.model)));
    } else if (data.last_provider && data.last_provider !== 'elivagar') {
      chips.appendChild(chip('idle', 'muted'));
    }
    detail.textContent = [
      `Request ${Number(stats.requests || 0)}`,
      `error ${Number(stats.errors || 0)}`,
      `in ${fmtTok(stats.input_tokens)}`,
      `out ${fmtTok(stats.output_tokens)}`,
      `cache-read ${fmtTok(stats.cache_read_tokens)}`,
      `TTFT ${Number(stats.avg_ttft_ms || 0)} ms`,
      `latency ${Number(stats.avg_latency_ms || 0)} ms`,
      `est. $${Number(stats.cost_usd || 0).toFixed(4)}`,
    ].join(' · ');
    place();
  }

  window.__elivagarAgyInline = {
    update(data) {
      latest = data || null;
      if (!latest) {
        if (host) host.style.display = 'none';
        return;
      }
      render();
    },
    place,
    dispose() {
      latest = null;
      if (placeTimer) { clearInterval(placeTimer); placeTimer = null; }
      if (host) { host.remove(); host = null; }
      shadow = null;
      bar = null;
      chips = null;
      detail = null;
    },
  };
  placeTimer = setInterval(place, 1200);
  window.addEventListener('resize', place);
  render();
}

const conns = new Map();
let lastPort = 0;
let polling = false;

function disposeAll() {
  for (const [, conn] of conns) {
    if (conn.cdp && !conn.cdp.closed) {
      conn.cdp.send('Runtime.evaluate', {
        expression: 'window.__elivagarAgyInline && window.__elivagarAgyInline.dispose()',
        awaitPromise: false,
      }, 1000).catch(() => {});
    }
    conn.cdp?.close();
  }
  conns.clear();
}

async function tick(gateway) {
  if (polling) return;
  polling = true;
  try {
    let setting;
    try {
      setting = await fetchJson(`${gateway}/api/v1/elivagar/inline`, 2000);
    } catch {
      return;
    }
    if (!setting.enabled) {
      if (conns.size) disposeAll();
      return;
    }
    let live;
    try {
      live = await fetchJson(`${gateway}/api/v1/elivagar/live`, 5000);
    } catch {
      live = { ok: true, scope: 'elivagar', connected: false, state: 'gateway_offline' };
    }
    if (!live || live.scope !== 'elivagar') return;

    const port = await debugPort();
    if (!port) {
      if (conns.size) disposeAll();
      return;
    }
    if (lastPort && lastPort !== port) {
      disposeAll();
      lastPort = 0;
    }
    lastPort = port;

    let targets;
    try {
      targets = await fetchJson(`http://127.0.0.1:${port}/json/list`, 2000);
    } catch {
      if (conns.size) disposeAll();
      return;
    }
    const pages = targets.filter((target) => validPageTarget(target, port));
    const liveIds = new Set(pages.map((page) => page.id));
    for (const [id, conn] of conns) {
      if (!liveIds.has(id)) {
        conn.cdp.close();
        conns.delete(id);
      }
    }
    for (const page of pages) {
      let conn = conns.get(page.id);
      if (!conn || conn.cdp.closed) {
        const cdp = new Cdp(page.webSocketDebuggerUrl);
        try {
          await cdp.open();
        } catch {
          continue;
        }
        conn = { cdp };
        conns.set(page.id, conn);
      }
      try {
        await conn.cdp.send('Runtime.evaluate', {
          expression: `(${pageBootstrap.toString()})()`,
          awaitPromise: false,
        }, 3000);
        await conn.cdp.send('Runtime.evaluate', {
          expression: `window.__elivagarAgyInline && window.__elivagarAgyInline.update(${JSON.stringify(live)})`,
          awaitPromise: false,
        }, 3000);
      } catch {
        conn.cdp.close();
        conns.delete(page.id);
      }
    }
  } finally {
    polling = false;
  }
}

/** Start polling the gateway setting and attach to an already-running debug renderer. */
export function startInlineWidget(gateway) {
  let timer = null;
  const run = () => tick(gateway).catch(() => {});
  run();
  timer = setInterval(run, 2500);
  if (timer.unref) timer.unref();
}
