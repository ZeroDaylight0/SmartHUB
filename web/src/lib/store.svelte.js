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
export function toast(text, kind = 'info', ms = 3500) {
  const id = ++tid;
  app.toasts.push({ id, text, kind });
  setTimeout(() => {
    const i = app.toasts.findIndex((t) => t.id === id);
    if (i >= 0) app.toasts.splice(i, 1);
  }, ms);
}

export async function loadConfig() {
  const r = await api.get('/api/config');
  app.config = r.config;
  app.proxies = r.proxies;
  app.version = r.version;
  app.lan = r.lan || [];
}

export async function loadTopics() {
  const r = await api.get('/api/mqtt/topics');
  mqtt.topics.clear();
  for (const t of r.topics) mqtt.topics.set(t.t, t);
  app.rate = r.rate;
  app.mqtt = r.connected;
  mqttTick.v++;
}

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
  es.onerror = () => { app.mqtt = false; };
  api.get('/api/status').then((s) => { app.mqtt = s.mqtt; app.openhab = s.openhab; }).catch(() => {});
}
