// Shared live state, fed by one event stream from the backend.
import { api } from './api.js';

export const app = $state({
  view: 'dashboard',
  config: null,
  proxies: {},
  version: '',
  lan: [],
  mqtt: false,
  openhab: false,
  rate: 0,
  backend: true,
  hasPassword: false,
  local: true, // opened on this PC (no password needed)
  needLogin: false, // the SmartHub program itself answers
  wizardPrefill: null,
  toasts: [],
});

// item states (openHAB), plain object for cheap reads
export const items = $state({});

// MQTT topics: Map is kept outside $state for speed, a counter signals changes
export const mqtt = {
  topics: new Map(),
  listeners: new Set(),
};
export const mqttTick = $state({ v: 0 });

const discListeners = new Set();
export function onDiscovery(fn) { discListeners.add(fn); return () => discListeners.delete(fn); }

let tid = 0;
export function toast(text, kind = 'info', ms = kind === 'error' ? 6000 : 3500) {
  const id = ++tid;
  // the same message twice in a row is shown once
  const same = app.toasts.find((t) => t.text === text && t.kind === kind);
  if (same) dismiss(same.id);
  app.toasts.push({ id, text, kind });
  if (app.toasts.length > 4) app.toasts.splice(0, app.toasts.length - 4);
  setTimeout(() => dismiss(id), ms);
}

export function dismiss(id) {
  const i = app.toasts.findIndex((t) => t.id === id);
  if (i >= 0) app.toasts.splice(i, 1);
}

export async function loadConfig() {
  const r = await api.get('/api/config');
  app.config = r.config;
  app.proxies = r.proxies;
  app.version = r.version;
  app.lan = r.lan || [];
  app.hasPassword = !!r.hasPassword;
  app.local = r.local !== false;
}

export async function loadTopics() {
  const r = await api.get('/api/mqtt/topics');
  mqtt.topics.clear();
  for (const t of r.topics) mqtt.topics.set(t.t, t);
  app.rate = r.rate;
  app.mqtt = r.connected;
  mqttTick.v++;
}

const reconnectListeners = new Set();
/** Run fn when the event stream is back after a break: whatever came meanwhile was missed. */
export function onReconnect(fn) { reconnectListeners.add(fn); return () => reconnectListeners.delete(fn); }

let hadStream = false;
export function connectEvents() {
  const es = new EventSource('/api/events');
  es.onmessage = (e) => {
    let m;
    try { m = JSON.parse(e.data); } catch { return; }
    switch (m.k) {
      case 'st':
        for (const k in m.d) {
          if (items[k]) items[k].s = m.d[k];
          else items[k] = { s: m.d[k] };
        }
        break;
      case 'mqtt':
        for (const u of m.d.u) {
          if (u.d) mqtt.topics.delete(u.t);
          else mqtt.topics.set(u.t, u);
        }
        app.rate = m.d.rate;
        mqttTick.v++;
        for (const fn of mqtt.listeners) fn(m.d.u);
        break;
      case 'mq':
        app.mqtt = m.d;
        break;
      case 'oh':
        app.openhab = m.d;
        break;
      case 'disc':
        for (const fn of discListeners) fn(m.d);
        break;
    }
  };
  // the backend only reports changes, so after every (re)connect ask for the current state
  const status = () => api.get('/api/status').then((s) => { app.mqtt = s.mqtt; app.openhab = s.openhab; app.backend = true; }).catch(() => {});
  es.onopen = () => {
    status();
    if (hadStream) for (const fn of reconnectListeners) fn();
    hadStream = true;
  };
  es.onerror = () => {
    app.mqtt = false; app.openhab = false; app.backend = false;
    // The browser retries a lost connection itself, but gives up for good when the
    // server answers with an error, e.g. 401 after the session ran out.
    if (es.readyState === 2) { es.close(); retryEvents(); }
  };
  status();
}

function retryEvents() {
  setTimeout(() => {
    // a 401 here also brings up the login form
    api.get('/api/status').then(connectEvents, retryEvents);
  }, 3000);
}
