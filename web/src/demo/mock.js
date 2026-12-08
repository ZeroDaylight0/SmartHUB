// Browser-only demo: answers the /api/* calls and the event stream with sample data,
// so the interface runs on a static page without openHAB, Node-RED or a broker.
// Nothing is saved or sent anywhere.

const BRIDGE = 'a1b2c3d4e5';
const FLOW = '5c0ffee5c0ffee01';
const now = () => Date.now() / 1000;

// ---------- sample house ----------
// gen(t) returns the value at unix time t, so history and live values agree.
const day = (t) => ((t / 3600 + 2) % 24); // local-ish hour of the day
const sun = (t) => Math.max(0, Math.sin(((day(t) - 6.5) / 13) * Math.PI));
const wave = (t, p, a) => Math.sin((t / p) * 2 * Math.PI) * a;
const hash = (n, k) => {
  const x = Math.sin(n * 12.9898 + k * 78.233) * 43758.5453;
  return x - Math.floor(x) - 0.5;
};
// smooth value noise (20-minute knots) plus a little per-minute jitter, in -0.5..0.5
const noise = (t, k) => {
  const u = t / 1200, i = Math.floor(u), f = u - i, s = f * f * (3 - 2 * f);
  return (hash(i, k) * (1 - s) + hash(i + 1, k) * s) * 0.8 + hash(Math.floor(t / 60), k + 50) * 0.2;
};
const load = (t) => 180 + 420 * Math.max(0, Math.sin(((day(t) - 7) / 16) * Math.PI)) + 140 * (noise(t, 3) + 0.5);

const DEV = [
  {
    name: 'Inverter', ip: '192.168.1.21', id: '1_21', values: [
      { key: 'voltage', title: 'Voltage', unit: 'V', gen: (t) => 229.5 + wave(t, 6 * 3600, 1.8) - load(t) / 400 + noise(t, 1) * 0.5 },
      { key: 'current', title: 'Current', unit: 'A', gen: (t) => load(t) / 230 },
      { key: 'power', title: 'Power', unit: 'W', gen: (t) => load(t) },
      { key: 'frequency', title: 'Frequency', unit: 'Hz', gen: (t) => 50 + noise(t, 2) * 0.08 },
      { key: 'energy', title: 'Energy', unit: 'kWh', gen: (t) => 1834.2 + (t - 1.79e9) / 3600 * 0.38 },
    ],
  },
  {
    name: 'Solar_Charger', ip: '192.168.1.27', id: '1_27', values: [
      { key: 'pv_voltage', title: 'PV Voltage', unit: 'V', gen: (t) => (sun(t) > 0.02 ? 96 + 14 * sun(t) + noise(t, 4) * 2 : 2 + noise(t, 4)) },
      { key: 'pv_current', title: 'PV Current', unit: 'A', gen: (t) => Math.max(0, 11.5 * sun(t) * (0.85 + 0.3 * (noise(t, 5) + 0.5))) },
      { key: 'pv_power', title: 'PV Power', unit: 'W', gen: (t) => Math.max(0, 1240 * sun(t) * (0.85 + 0.3 * (noise(t, 5) + 0.5))) },
      { key: 'pv_energy', title: 'PV Energy Today', unit: 'kWh', gen: (t) => 7.9 * (1 - Math.cos(Math.min(1, Math.max(0, (day(t) - 6.5) / 13)) * Math.PI)) / 2 },
    ],
  },
  {
    name: 'LiFePO4_BMS', ip: '192.168.1.34', id: '1_34', cells: 4, values: [
      { key: 'voltage', title: 'Voltage', unit: 'V', group: 'main', gen: (t) => cell(t, 1) + cell(t, 2) + cell(t, 3) + cell(t, 4) },
      { key: 'current', title: 'Current', unit: 'A', group: 'main', gen: (t) => (1240 * sun(t) * 0.8 - load(t)) / 13.2 },
      { key: 'soc', title: 'SOC', unit: '%', group: 'bms', gen: (t) => 46 + 40 * sun(t) + 8 * Math.sin(((day(t) - 13) / 24) * 2 * Math.PI) },
      { key: 'bms_temperature', title: 'BMS Temperature', unit: '°C', group: 'bms', gen: (t) => 24 + 6 * sun(t) + noise(t, 9) },
      ...[1, 2, 3, 4].map((i) => ({ key: `cell${i}`, title: `Voltage_cell${i}`, unit: 'V', group: 'cells', gen: (t) => cell(t, i) })),
    ],
  },
  {
    name: 'Garage_Climate', ip: '192.168.1.40', id: '1_40', values: [
      { key: 'temperature', title: 'Temperature', unit: '°C', gen: (t) => 8 + 5 * Math.sin(((day(t) - 9) / 24) * 2 * Math.PI) + noise(t, 7) * 0.4 },
      { key: 'humidity', title: 'Humidity', unit: '%', gen: (t) => 63 - 9 * Math.sin(((day(t) - 9) / 24) * 2 * Math.PI) + noise(t, 8) },
    ],
  },
];
function cell(t, i) {
  return 3.28 + 0.07 * sun(t) - 0.03 * Math.max(0, Math.sin(((day(t) - 17) / 24) * 2 * Math.PI)) + [0, -0.006, 0.004, -0.011][i - 1] + noise(t, 10 + i) * 0.004;
}

const ident = (s) => String(s).replace(/[^A-Za-z0-9_]+/g, '_').replace(/_+/g, '_').replace(/^_|_$/g, '');
const pattern = (u) => (u === '' ? '%.2f' : u === '%' ? '%.2f %%' : `%.2f ${u}`);

const itemGen = {}; // item -> generator
const itemMeta = {}; // item -> {l, t, p}
const page = []; // dashboard blocks

for (const d of DEV) {
  const name = (v) => `${d.name}_${v.key}_${d.id}`;
  for (const v of d.values) {
    itemGen[name(v)] = v.gen;
    itemMeta[name(v)] = { l: `${d.name} ${v.title}`, t: 'Number', p: pattern(v.unit) };
  }
  const card = (v, width) => ({ title: v.title, item: name(v), trend: name(v), footer: v.unit, analyzer: [name(v)], width });
  const cards = [];
  for (const g of ['main', 'bms', 'cells']) {
    const vs = d.values.filter((v) => (v.group || 'main') === g);
    vs.forEach((v, i) => cards.push(card(v, g === 'cells' ? '25' : i === vs.length - 1 && vs.length % 2 && vs.length > 1 ? '100' : '50')));
  }
  if (d.cells) {
    const total = d.values.find((v) => v.key === 'voltage');
    cards.push({ ...card(total, '100'), title: `${d.cells}cells_in_1graph`, analyzer: d.values.filter((v) => v.group === 'cells').map(name) });
  }
  page.push({ title: `${d.name} ${d.ip}`, cards });
}

function states() {
  const t = now(), out = {};
  for (const k in itemGen) out[k] = itemGen[k](t).toFixed(4);
  return out;
}

const RANGES = { '1h': 3600, '6h': 21600, '12h': 43200, '24h': 86400, '3d': 259200, '7d': 604800, '30d': 2592000, '365d': 31536000 };
function history(q) {
  const dur = RANGES[q.get('range')] || 86400;
  const points = Math.min(1000, +q.get('points') || 200);
  const end = now(), out = {};
  for (const it of (q.get('items') || '').split(',').filter(Boolean)) {
    const g = itemGen[it];
    if (!g) { out[it] = []; continue; }
    const arr = [];
    for (let i = 0; i <= points; i++) {
      const t = end - dur + (dur * i) / points;
      arr.push([Math.round(t), +g(t).toFixed(3)]);
    }
    out[it] = arr;
  }
  return out;
}

// ---------- MQTT ----------
const topics = new Map(); // t -> {t,p,prev,n,ts,r,q,hist}
let rate = 0, sent = 0;
function setTopic(t, p, retained = false) {
  if (p === '') { topics.delete(t); return { t, d: true }; }
  const o = topics.get(t) || { t, n: 0, q: 0, r: retained, hist: [] };
  o.prev = o.p; o.p = p; o.n++; o.ts = Date.now(); o.r = retained || o.r;
  const v = parseFloat(p);
  if (/^\s*-?[\d.]+\s*$/.test(p) && Number.isFinite(v)) {
    o.hist.push({ t: o.ts / 1000, v });
    if (o.hist.length > 300) o.hist.shift();
  }
  topics.set(t, o);
  sent++;
  return { t, p: o.p, n: o.n, ts: o.ts, r: o.r };
}
const r2 = (x) => Math.round(x * 100) / 100;
function tick() {
  const t = now(), u = [];
  const g = (d, k) => DEV[d].values.find((v) => v.key === k).gen(t);
  const iso = new Date().toISOString().slice(0, 19);
  u.push(setTopic('tele/tasmota_1_21/SENSOR', JSON.stringify({
    Time: iso, ENERGY: { TotalStartTime: '2024-03-01T10:12:40', Total: +g(0, 'energy').toFixed(3), Yesterday: 9.412, Today: 6.218,
      Power: Math.round(g(0, 'power')), ApparentPower: Math.round(g(0, 'power') * 1.05), Factor: 0.95,
      Frequency: r2(g(0, 'frequency')), Voltage: +g(0, 'voltage').toFixed(1), Current: +g(0, 'current').toFixed(3) },
  })));
  u.push(setTopic('tele/tasmota_1_27/SENSOR', JSON.stringify({
    Time: iso, VEDIRECT: { PV: { Voltage: r2(g(1, 'pv_voltage')), Current: r2(g(1, 'pv_current')), Power: Math.round(g(1, 'pv_power')) }, YieldToday: r2(g(1, 'pv_energy')), State: 'Bulk' },
  })));
  const cells = [1, 2, 3, 4].map((i) => +cell(t, i).toFixed(3));
  u.push(setTopic('tele/tasmota_1_34/SENSOR', JSON.stringify({
    Time: iso, JKBMS: { Voltage: r2(g(2, 'voltage')), Current: r2(g(2, 'current')), SOC: Math.round(g(2, 'soc')), MOS_Temp: +g(2, 'bms_temperature').toFixed(1),
      Cell1: cells[0], Cell2: cells[1], Cell3: cells[2], Cell4: cells[3], Delta: +(Math.max(...cells) - Math.min(...cells)).toFixed(3) },
  })));
  u.push(setTopic('tele/tasmota_1_40/SENSOR', JSON.stringify({ Time: iso, AM2301: { Temperature: +g(3, 'temperature').toFixed(1), Humidity: +g(3, 'humidity').toFixed(1), DewPoint: 2.1 }, TempUnit: 'C' })));
  // what Node-RED republishes for openHAB
  for (const d of DEV) {
    for (const v of d.values) u.push(setTopic(`tele/tasmota_${d.id}/SENSOR/${v.key}`, r2(v.gen(t)).toFixed(2)));
  }
  u.push(setTopic('esphome/jk-bms-monitor/sensor/total_voltage/state', r2(g(2, 'voltage') + 0.02).toFixed(2)));
  u.push(setTopic('esphome/jk-bms-monitor/sensor/state_of_charge/state', Math.round(g(2, 'soc')).toString()));
  u.push(setTopic('esphome/esp32-pzem-eth/sensor/pzem_voltage/state', (g(0, 'voltage') - 0.4).toFixed(1)));
  return u.filter((x) => x);
}
function initTopics() {
  for (const d of DEV) {
    setTopic(`tele/tasmota_${d.id}/LWT`, 'Online', true);
    setTopic(`tele/tasmota_${d.id}/STATE`, JSON.stringify({ Time: new Date().toISOString().slice(0, 19), Uptime: '12T04:31:07', Heap: 24, Wifi: { SSId: 'home', RSSI: 76, Signal: -62, Channel: 6 } }), true);
    setTopic(`stat/tasmota_${d.id}/RESULT`, JSON.stringify({ POWER: 'ON' }));
  }
  setTopic('esphome/jk-bms-monitor/status', 'online', true);
  setTopic('esphome/esp32-pzem-eth/status', 'online', true);
  setTopic('homeassistant/sensor/jk-bms-monitor/total_voltage/config', JSON.stringify({ name: 'Total Voltage', state_topic: 'esphome/jk-bms-monitor/sensor/total_voltage/state', unit_of_measurement: 'V', device_class: 'voltage' }), true);
  setTopic('zigbee2mqtt/bridge/state', JSON.stringify({ state: 'online' }), true);
  setTopic('zigbee2mqtt/door_sensor', JSON.stringify({ battery: 92, contact: true, linkquality: 116, voltage: 3005 }));
  // a few minutes of history for the numeric topics
  const real = Date.now;
  for (let i = 60; i > 0; i--) {
    Date.now = () => real() - i * 5000;
    tick();
  }
  Date.now = real;
  sent = 0;
}

// ---------- discovery ----------
const seen = Math.floor(Date.now() / 1000) - 120;
let devices = [
  { ip: '192.168.1.21', kind: 'tasmota', name: 'Inverter', title: 'Inverter', topic: 'tasmota_1_21', version: '14.6.0(tasmota)', online: true, lastSeen: seen, known: true, thingUid: `mqtt:topic:${BRIDGE}:1_21` },
  { ip: '192.168.1.27', kind: 'tasmota', name: 'Solar_Charger', title: 'Solar_Charger', topic: 'tasmota_1_27', version: '14.6.0(tasmota)', online: true, lastSeen: seen, known: true, thingUid: `mqtt:topic:${BRIDGE}:1_27` },
  { ip: '192.168.1.34', kind: 'tasmota', name: 'LiFePO4_BMS', title: 'LiFePO4_BMS', topic: 'tasmota_1_34', version: '14.6.0(tasmota)', online: true, lastSeen: seen, known: true, thingUid: `mqtt:topic:${BRIDGE}:1_34` },
  { ip: '192.168.1.40', kind: 'tasmota', name: 'Garage_Climate', title: 'Garage_Climate', topic: 'tasmota_1_40', version: '14.4.1(tasmota)', online: true, lastSeen: seen, known: true, thingUid: `mqtt:topic:${BRIDGE}:1_40` },
  { ip: '192.168.1.47', kind: 'esphome', name: 'esp32-pzem-eth', title: 'esp32-pzem-eth', online: true, lastSeen: seen, known: false },
  { ip: '192.168.1.52', kind: 'tasmota', name: 'Shed-Meter', title: 'Shed-Meter', topic: 'tasmota_1_52', version: '14.6.0(tasmota)', online: true, lastSeen: seen, known: false,
    sensors: { Time: '2026-12-06T18:00:00', ENERGY: { Total: 412.551, Today: 1.203, Power: 86, Voltage: 231.4, Current: 0.392, Factor: 0.88, Frequency: 50 } } },
  { ip: '192.168.1.63', kind: 'arduino', name: 'ESP8266 INA219', title: 'ESP8266 INA219', online: true, lastSeen: seen, known: false },
  { ip: '192.168.1.80', kind: 'esphome', name: 'jk-bms-monitor', title: 'jk-bms-monitor', online: true, lastSeen: seen, known: false },
];

// ---------- config ----------
let config = {
  listen: '127.0.0.1:8787', openInBrowser: false,
  openhab: { url: 'http://192.168.1.10:8080', token: '', page: 'overview', bridgeId: BRIDGE },
  nodered: { url: 'http://192.168.1.10:1880', flowId: FLOW, brokerId: 'b0b0b0b0b0b0b0b0' },
  mqtt: { host: '192.168.1.10', port: 1883, user: '', password: '' },
  discovery: { subnets: ['192.168.1'], from: 6, to: 248, port: 80, topicTpl: 'tele/tasmota_{id}/SENSOR' },
  services: [
    { id: 'openhab', name: 'openHAB', url: 'http://192.168.1.10:8080', icon: 'home' },
    { id: 'nodered', name: 'Node-RED', url: 'http://192.168.1.10:1880', icon: 'flow' },
  ],
};
const flows = [{ id: FLOW, label: 'Devices' }, { id: '7e57ab1e7e57ab1e', label: 'Garden' }];

// ---------- wizard (same rules as the real backend) ----------
function yamlScalar(v) {
  if (typeof v === 'string') {
    if (v && /^[A-Za-z_][A-Za-z0-9_ .\-()/]*$/.test(v) && !v.endsWith(' ') && !['true', 'false', 'null', 'yes', 'no'].includes(v)) return v;
    return JSON.stringify(v);
  }
  return String(v);
}
function toYAML(v, indent) {
  const pad = '  '.repeat(indent);
  let s = '';
  if (Array.isArray(v)) {
    for (const it of v) {
      if (it && typeof it === 'object') s += pad + '- ' + toYAML(it, indent + 1).slice(pad.length + 2);
      else s += `${pad}- ${yamlScalar(it)}\n`;
    }
    return s;
  }
  for (const [k, c] of Object.entries(v)) {
    if (Array.isArray(c)) s += c.length ? `${pad}${k}:\n${toYAML(c, indent + 1)}` : `${pad}${k}: []\n`;
    else if (c && typeof c === 'object') s += Object.keys(c).length ? `${pad}${k}:\n${toYAML(c, indent + 1)}` : `${pad}${k}: {}\n`;
    else s += `${pad}${k}: ${yamlScalar(c)}\n`;
  }
  return s;
}

function buildPlan(req) {
  const name = (req.name || '').trim(), ip = (req.ip || '').trim();
  if (!name || !ip) throw new Error('укажите имя устройства и IP');
  if (!req.values?.length) throw new Error('отметьте хотя бы одну величину');
  const p4 = ip.split('.');
  const id = ident(req.deviceId || (p4.length === 4 ? `${p4[2]}_${p4[3]}` : ip));
  const nameId = ident(name);
  if (!nameId) throw new Error('имя устройства должно содержать буквы или цифры');
  const thingUid = `mqtt:topic:${BRIDGE}:${id}`;
  const plan = { thingUid, thingLabel: `${name} ${ip}`, thingExists: devices.some((d) => d.thingUid === thingUid), items: [], blockTitle: `${name} ${ip}`, warnings: [] };
  const itemOf = {};
  for (const v of req.values) {
    if (!String(v.topic || '').trim()) throw new Error('не указан топик для ' + v.title);
    const n = `${nameId}_${v.key}_${id}`;
    itemOf[v.key] = n;
    const exists = !!itemGen[n];
    plan.items.push({ name: n, label: `${name} ${v.title}`, unit: v.unit, channel: `${thingUid}:${id}_${v.key}`, topic: v.topic, exists });
    if (exists) plan.warnings.push(`Item ${n} уже есть: оставлю его как есть и только привяжу к каналу`);
  }
  const card = (title, item, unit, an, width) => ({
    component: 'oh-grid-col', config: { width },
    slots: { default: [{ component: 'oh-label-card', config: { action: 'analyzer', actionAnalyzerCoordSystem: 'time', actionAnalyzerItems: an, footer: unit, item, title, trendItem: item } }] },
  });
  const rows = [];
  for (const g of ['main', 'bms', 'solar', 'cells']) {
    const vs = req.values.filter((v) => (v.group || 'main') === g);
    const cols = vs.map((v, i) => card(v.title, itemOf[v.key], v.unit, [itemOf[v.key]], g === 'cells' ? '25' : i === vs.length - 1 && vs.length % 2 && vs.length > 1 ? '100' : '50'));
    if (g === 'cells') {
      for (const cb of req.combined || []) {
        const an = cb.analyzer.map((k) => itemOf[k]).filter(Boolean);
        const unit = req.values.find((v) => v.key === cb.item)?.unit || '';
        if (itemOf[cb.item] && an.length) cols.push(card(cb.title, itemOf[cb.item], unit, an, '100'));
      }
    }
    if (cols.length) rows.push({ component: 'oh-grid-row', config: {}, slots: { default: cols } });
  }
  plan.block = { component: 'oh-block', config: { title: plan.blockTitle }, slots: { default: rows } };
  plan.blockYaml = toYAML([plan.block], 1);
  if (req.addToPage && page.some((b) => b.title === plan.blockTitle)) {
    plan.blockExists = true;
    plan.warnings.push(`На странице уже есть блок «${plan.blockTitle}»: новый добавлять не буду`);
  }
  if (req.nodered?.enabled) {
    const n = req.values.filter((v) => v.jsonPath).length;
    const target = req.nodered.flowId === 'new' ? `новый поток «${req.nodered.newLabel || name}»` : `поток ${req.nodered.flowId || FLOW}`;
    plan.nodered = `${target}: слушаю ${req.nodered.sourceTopic}, разбираю JSON и публикую ${n} значений в отдельные топики`;
    if (!n) plan.warnings.push('Node-RED включён, но ни у одной величины не указано поле JSON');
  }
  plan._values = req.values;
  return plan;
}

function applyPlan(req) {
  const plan = buildPlan(req);
  const steps = [];
  const typical = { V: 230, A: 1.6, W: 360, kWh: 120, '%': 62, '°C': 21, Hz: 50, VA: 380, var: 60 };
  for (const [i, v] of plan._values.entries()) {
    const it = plan.items[i];
    if (!itemGen[it.name]) {
      const k = 20 + i, base = v.group === 'cells' ? 3.3 : typical[v.unit] ?? 10;
      const swing = { V: 0.008, Hz: 0.001, kWh: 0 }[v.unit] ?? 0.25;
      itemGen[it.name] = v.unit === 'kWh'
        ? (t) => base + (t - 1.79e9) / 3600 * 0.15
        : (t) => base * (1 + swing * (Math.sin(((day(t) - 8) / 24) * 2 * Math.PI) + noise(t, k)));
      itemMeta[it.name] = { l: it.label, t: 'Number', p: pattern(v.unit) };
    }
  }
  steps.push({ name: `Thing ${plan.thingUid}`, ok: true, msg: plan.thingExists ? 'добавлены каналы' : 'создан' });
  steps.push({ name: `Items: ${plan.items.length}`, ok: true, msg: 'с форматом %.2f и единицами' });
  steps.push({ name: 'Связи каналов с items', ok: true });
  if (req.nodered?.enabled) steps.push({ name: 'Node-RED', ok: true, msg: plan.nodered });
  if (req.addToPage && !plan.blockExists) {
    const cards = [];
    for (const row of plan.block.slots.default) {
      for (const col of row.slots.default) {
        const c = col.slots.default[0].config;
        cards.push({ title: c.title, item: c.item, trend: c.trendItem, footer: c.footer, analyzer: c.actionAnalyzerItems, width: col.config.width });
      }
    }
    page.push({ title: plan.blockTitle, cards });
    steps.push({ name: `Блок «${plan.blockTitle}» в конце страницы overview`, ok: true, msg: 'копия страницы сохранена в backups/' });
  }
  const known = devices.find((d) => d.ip === req.ip.trim());
  if (known) { known.known = true; known.thingUid = plan.thingUid; }
  return { ok: true, steps, plan: { ...plan, _values: undefined, block: undefined } };
}

// ---------- event stream ----------
const streams = new Set();
function emit(k, d) {
  const data = JSON.stringify({ k, d });
  for (const es of streams) es._msg(data);
}

class DemoEventSource extends EventTarget {
  constructor(url) {
    super();
    this.url = url; this.readyState = 0; this.onmessage = null; this.onerror = null; this.onopen = null;
    streams.add(this);
    setTimeout(() => { this.readyState = 1; this.onopen?.({}); }, 50);
  }
  _msg(data) {
    const e = new MessageEvent('message', { data });
    this.onmessage?.(e);
    this.dispatchEvent(e);
  }
  close() { this.readyState = 2; streams.delete(this); }
}

let scanning = false;
function scan() {
  if (scanning) return { started: false };
  scanning = true;
  const total = 243;
  let done = 0;
  const iv = setInterval(() => {
    done = Math.min(total, done + 16);
    emit('disc', { done, total });
    if (done === 64) emit('disc', { found: devices[5] });
    if (done === 144) emit('disc', { found: devices[7] });
    if (done >= total) {
      clearInterval(iv);
      scanning = false;
      for (const d of devices) d.lastSeen = Math.floor(Date.now() / 1000);
      emit('disc', { finished: true, count: devices.length });
    }
  }, 180);
  return { started: true };
}

// ---------- fetch ----------
function json(data, status = 200) {
  return new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } });
}

async function route(method, url, body) {
  const q = url.searchParams;
  const p = url.pathname.replace(/^.*\/api\//, '/api/');
  switch (`${method} ${p}`) {
    case 'GET /api/config': return json({ config, proxies: {}, version: '1.3.0', demo: true, lan: ['192.168.1.50:8787'] });
    case 'PUT /api/config': config = body; return json({ ok: true });
    case 'GET /api/status': return json({ mqtt: true, openhab: true });
    case 'GET /api/oh/dashboard': {
      const items = {};
      const st = states();
      for (const k in itemMeta) items[k] = { ...itemMeta[k], s: st[k] };
      return json({ page: 'overview', title: 'Overview', blocks: page, items });
    }
    case 'GET /api/oh/history': return json(history(q));
    case 'GET /api/oh/persistence': return json([{ id: 'rrd4j', label: 'RRD4j', type: 'Queryable' }, { id: 'influxdb', label: 'InfluxDB', type: 'Queryable' }]);
    case 'POST /api/oh/command': return json({ ok: true });
    case 'GET /api/mqtt/topics':
      return json({ connected: true, rate, topics: [...topics.values()].map(({ t, p, n, ts, r }) => ({ t, p, n, ts, r })) });
    case 'GET /api/mqtt/topic': {
      const o = topics.get(q.get('t'));
      return json(o ? { ...o, hist: o.hist.length ? o.hist : null } : { t: q.get('t'), missing: true });
    }
    case 'POST /api/mqtt/publish': {
      const u = setTopic(body.topic, body.payload ?? '', !!body.retain);
      emit('mqtt', { u: [u], rate });
      return json({ ok: true });
    }
    case 'POST /api/mqtt/clear': {
      const list = [...topics.keys()].filter((t) => t === body.topic || (body.subtree && t.startsWith(body.topic + '/')));
      const u = list.filter((t) => topics.get(t).r).map((t) => setTopic(t, ''));
      emit('mqtt', { u, rate });
      return json({ cleared: u.length });
    }
    case 'GET /api/nodered/flows':
      return json({ flows, brokers: [{ id: 'b0b0b0b0b0b0b0b0', name: 'mosquitto', broker: '192.168.1.10', port: '1883' }] });
    case 'POST /api/wizard/plan': {
      const pl = buildPlan(body);
      return json({ ...pl, _values: undefined, block: undefined });
    }
    case 'POST /api/wizard/apply': return json(applyPlan(body));
    case 'GET /api/discovery': return json({ devices, scanning });
    case 'POST /api/discovery/scan': return json(scan());
    case 'POST /api/discovery/hide':
    case 'POST /api/discovery/unhide':
      for (const d of devices) if (body.ips.includes(d.ip)) d.hidden = p.endsWith('/hide');
      return json({ ok: true });
    case 'POST /api/discovery/manual': {
      if (body.remove) { devices = devices.filter((d) => d.ip !== body.ip); return json({ ok: true }); }
      if (!/^\d+\.\d+\.\d+\.\d+$/.test(body.ip || '')) return json({ error: 'неверный IP-адрес' }, 400);
      const d = { ip: body.ip, kind: 'other', name: body.name || body.ip, title: body.name || body.ip, manual: true, online: false, lastSeen: 0, known: false };
      devices = [...devices.filter((x) => x.ip !== d.ip), d];
      return json(d);
    }
  }
  return json({ error: 'в демо недоступно' }, 404);
}

export function installDemo() {
  initTopics();
  const realFetch = window.fetch.bind(window);
  window.fetch = async (input, init = {}) => {
    const url = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (!url.pathname.includes('/api/')) return realFetch(input, init);
    const method = (init.method || 'GET').toUpperCase();
    let body;
    try { body = init.body ? JSON.parse(init.body) : undefined; } catch { body = undefined; }
    await new Promise((r) => setTimeout(r, 40 + Math.random() * 80));
    try { return await route(method, url, body); } catch (e) { return json({ error: e.message }, 400); }
  };
  window.EventSource = DemoEventSource;

  setTimeout(() => { emit('mq', true); emit('oh', true); }, 300);
  setInterval(() => {
    const u = tick();
    rate = Math.round(sent / 2); sent = 0;
    emit('mqtt', { u, rate });
  }, 2000);
  setInterval(() => emit('st', states()), 3000);
}
