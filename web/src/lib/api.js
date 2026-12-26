// Small fetch helpers around the SmartHub backend.
import { t } from './i18n.js';

async function req(method, url, body) {
  const opt = { method, headers: {} };
  if (body !== undefined) {
    opt.headers['Content-Type'] = 'application/json';
    opt.body = JSON.stringify(body);
  }
  let r;
  try { r = await fetch(url, opt); }
  catch { throw new Error(t('Нет связи с программой SmartHub')); }
  let data = null;
  const text = await r.text();
  try { data = text ? JSON.parse(text) : null; } catch { data = text; }
  if (r.status === 401 && !url.endsWith('/api/login')) window.dispatchEvent(new Event('smarthub-login'));
  if (!r.ok) throw new Error((data && data.error) || `${r.status} ${r.statusText}`);
  return data;
}

export const api = {
  get: (u) => req('GET', u),
  post: (u, b) => req('POST', u, b ?? {}),
  put: (u, b) => req('PUT', u, b),
};

/** Format a value the way openHAB shows it: numbers with 2 decimals. */
export function fmtValue(state, pattern) {
  if (state == null || state === 'NULL' || state === 'UNDEF' || state === '') return '—';
  const num = parseFloat(state);
  if (!Number.isFinite(num) || !/^\s*-?[\d.]+(e[-+]?\d+)?(\s|$)/i.test(state)) return state;
  let digits = 2;
  if (pattern) {
    const m = /%(?:\d*)\.(\d+)f/.exec(pattern);
    if (m) digits = Math.min(+m[1], 10);
    else if (/%\d*d/.test(pattern)) digits = 0; // %d: whole numbers
  }
  return num.toFixed(digits);
}

export function timeAgo(ms) {
  if (!ms) return '';
  const s = Math.max(0, Math.round((Date.now() - ms) / 1000));
  if (s < 5) return t('только что');
  if (s < 60) return t('{0} с назад', s);
  const m = Math.round(s / 60);
  if (m < 60) return t('{0} мин назад', m);
  const h = Math.round(m / 60);
  if (h < 24) return t('{0} ч назад', h);
  return t('{0} д назад', Math.round(h / 24));
}

export async function copy(text) {
  try { await navigator.clipboard.writeText(text); return true; } catch { /* below */ }
  // the clipboard API only exists on https and localhost, not on http://192.168.…
  const a = document.createElement('textarea');
  a.value = text;
  a.style.cssText = 'position:fixed;opacity:0';
  document.body.appendChild(a);
  a.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch { /* not allowed */ }
  a.remove();
  return ok;
}
