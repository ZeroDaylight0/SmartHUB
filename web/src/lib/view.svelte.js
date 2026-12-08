// Screen state shared by the charts: pixel ratio, page zoom (Ctrl + wheel) and phone layout.

// Zoom steps of Chromium/WebView2; the measured ratio is snapped to the nearest one.
const STEPS = [25, 33, 50, 67, 75, 80, 90, 100, 110, 125, 150, 175, 200, 250, 300, 400, 500];

export const view = $state({
  dpr: window.devicePixelRatio || 1,
  zoom: 100,
  mobile: false,
  touch: matchMedia('(pointer: coarse)').matches,
});

function measureZoom() {
  // The window keeps its size in screen pixels while the page gets fewer CSS pixels,
  // so outer/inner width is the zoom factor (plus a few pixels of window frame).
  if (!window.outerWidth || !window.innerWidth) return 100;
  const raw = (window.outerWidth / window.innerWidth) * 100;
  let best = 100;
  for (const s of STEPS) if (Math.abs(s - raw) < Math.abs(best - raw)) best = s;
  return Math.abs(best - raw) / best < 0.06 ? best : Math.round(raw / 5) * 5;
}

const listeners = new Set();
/** Run fn whenever the pixel ratio changes (zoom, moving to another monitor). */
export function onPixelRatio(fn) { listeners.add(fn); return () => listeners.delete(fn); }

let mq;
function watchRatio() {
  mq?.removeEventListener('change', ratioChanged);
  const r = window.devicePixelRatio || 1;
  mq = matchMedia(`(resolution: ${r}dppx)`);
  mq.addEventListener('change', ratioChanged);
}
function ratioChanged() {
  view.dpr = window.devicePixelRatio || 1;
  update();
  for (const fn of listeners) fn(view.dpr);
  watchRatio();
}

const phone = matchMedia('(max-width: 760px)');
function update() {
  view.mobile = phone.matches;
  if (!view.touch) view.zoom = measureZoom();
}

phone.addEventListener('change', update);
window.addEventListener('resize', update);
watchRatio();
update();
