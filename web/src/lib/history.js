// Batched, cached history requests so a full dashboard costs openHAB a few calls.
import { api } from './api.js';

const cache = new Map(); // key -> { at, data }
const queue = new Map(); // key -> [resolve...]
let timer = null;

const TTL = 120_000;

export function sparkHistory(item, range = '24h', points = 90) {
  const key = `${item}|${range}|${points}`;
  const c = cache.get(key);
  if (c && Date.now() - c.at < TTL) return Promise.resolve(c.data);
  return new Promise((resolve) => {
    if (!queue.has(key)) queue.set(key, []);
    queue.get(key).push(resolve);
    if (!timer) timer = setTimeout(flush, 60);
  });
}

async function flush() {
  timer = null;
  // take the whole queue: a flush that starts while this one waits must not ask again
  const jobs = new Map(queue);
  queue.clear();
  const keys = [...jobs.keys()];
  // group by range/points
  const groups = new Map();
  for (const k of keys) {
    const [item, range, points] = k.split('|');
    const g = `${range}|${points}`;
    if (!groups.has(g)) groups.set(g, []);
    groups.get(g).push(item);
  }
  for (const [g, list] of groups) {
    const [range, points] = g.split('|');
    for (let i = 0; i < list.length; i += 20) {
      const chunk = list.slice(i, i + 20);
      let res = {};
      try {
        res = await api.get(`/api/oh/history?range=${range}&points=${points}&items=${chunk.map(encodeURIComponent).join(',')}`);
      } catch {
        res = {};
      }
      for (const item of chunk) {
        const key = `${item}|${range}|${points}`;
        const ok = Array.isArray(res?.[item]);
        const data = ok ? res[item] : [];
        if (ok) cache.set(key, { at: Date.now(), data }); // a failure is not worth remembering
        for (const r of jobs.get(key)) r(data);
      }
    }
  }
}

export async function chartHistory(itemsList, range) {
  const points = 800;
  return api.get(`/api/oh/history?range=${range}&points=${points}&items=${itemsList.map(encodeURIComponent).join(',')}`);
}
