<script>
  import { onMount } from 'svelte';
  import uPlot from 'uplot';
  import { chartHistory } from '../lib/history.js';
  import { items, toast } from '../lib/store.svelte.js';
  import { fmtValue } from '../lib/api.js';
  import Icon from './Icon.svelte';
  import { tooltipPlugin } from '../lib/tooltip.js';
  import { view } from '../lib/view.svelte.js';
  import { theme, chartTheme, seriesColors } from '../lib/theme.svelte.js';
  import { t } from '../lib/i18n.js';

  // redraw in the new colours when the theme changes
  let themeSeen = theme.dark;
  $effect(() => {
    const d = theme.dark;
    if (d === themeSeen) return;
    themeSeen = d;
    stats = stats.map((s, i) => ({ ...s, color: colors[i % colors.length] }));
    if (lastData) draw(lastData);
  });

  let { title, list, unit = '', onclose } = $props();
  const colors = $derived(seriesColors());
  const rangesList = ['1h', '6h', '12h', '24h', '3d', '7d', '30d', '365d'];
  const names = { '1h': t('1 ч'), '6h': t('6 ч'), '12h': t('12 ч'), '24h': t('Сутки'), '3d': t('3 дня'), '7d': t('Неделя'), '30d': t('Месяц'), '365d': t('Год') };

  let range = $state(localStorage.getItem('sh.range') || '24h');
  let box = $state();
  let plot;
  let loading = $state(false);
  let err = $state('');
  let stats = $state([]);
  let hidden = $state({});
  let lastData = $state(null); // what the chart shows now, for the CSV export

  // the shown period as a table: time, then one column per series
  function exportCSV() {
    if (!lastData || !lastData[0].length) return;
    const head = ['time', ...list].join(';');
    const rows = lastData[0].map((t, i) => {
      const d = new Date(t * 1000);
      const ts = `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
      return [ts, ...lastData.slice(1).map((s) => (s[i] == null ? '' : String(s[i]).replace('.', ',')))].join(';');
    });
    const text = '\ufeff' + [head, ...rows].join('\r\n'); // BOM + ";" + "," decimals: opens right in Excel
    const name = `${(title || 'chart').replace(/[^\p{L}\p{N}_-]+/gu, '_')}_${range}.csv`;
    if (window.SmartHubApp?.saveFile) {
      const where = window.SmartHubApp.saveFile(name, text);
      if (where) toast(t('Сохранено: ') + where, 'ok', 5000);
      return;
    }
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([text], { type: 'text/csv;charset=utf-8' }));
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 5000);
  }

  let reqId = 0;
  async function load() {
    const my = ++reqId; // a slow answer for an older range must not replace a newer one
    loading = true; err = '';
    localStorage.setItem('sh.range', range);
    try {
      const res = await chartHistory(list, range);
      if (my !== reqId) return;
      // merge series on one time axis
      const ts = new Set();
      const maps = list.map((n) => {
        const m = new Map();
        const arr = Array.isArray(res[n]) ? res[n] : [];
        for (const [t, v] of arr) { m.set(t, v); ts.add(t); }
        return m;
      });
      const xs = [...ts].sort((a, b) => a - b);
      const data = [xs, ...maps.map((m) => xs.map((t) => (m.has(t) ? m.get(t) : null)))];
      stats = list.map((n, i) => {
        const v = (Array.isArray(res[n]) ? res[n] : []).map((p) => p[1]);
        let min = null, max = null, sum = 0;
        for (const x of v) { if (min === null || x < min) min = x; if (max === null || x > max) max = x; sum += x; }
        return {
          name: n, color: colors[i % colors.length],
          min, max, avg: v.length ? sum / v.length : null,
          error: res[n]?.error,
        };
      });
      lastData = data;
      draw(data);
      if (!xs.length) err = stats.find((s) => s.error)?.error || t('Нет данных за этот период. Проверьте persistence для этих items.');
    } catch (e) {
      if (my !== reqId) return;
      err = e.message;
    }
    loading = false;
  }

  function draw(data) {
    plot?.destroy();
    if (!box) return; // closed while the data was loading
    const w = box.clientWidth, h = box.clientHeight;
    const ct = chartTheme();
    const axis = { stroke: ct.axis, grid: { stroke: ct.grid, width: 1 }, ticks: { stroke: ct.grid }, font: '11px Onest Variable, system-ui' };
    plot = new uPlot({
      width: w, height: h,
      cursor: { drag: { x: true, y: false }, points: { size: 7 } },
      scales: { x: { time: true } },
      axes: [{ ...axis, values: xLabels }, { ...axis, size: 56, values: (u, v) => v.map((x) => x.toFixed(2)) }],
      series: [
        {},
        ...list.map((n, i) => ({
          label: n, stroke: colors[i % colors.length], width: 1.8, spanGaps: true, show: !hidden[n],
          fill: list.length === 1 ? colors[0] + '22' : undefined,
        })),
      ],
      plugins: [tooltipPlugin({ fmt, unit })],
    }, data, box);
  }

  const pad2 = (n) => String(n).padStart(2, '0');
  function xLabels(u, splits) {
    const span = (u.scales.x.max - u.scales.x.min) || 1;
    return splits.map((t) => {
      const d = new Date(t * 1000);
      const hm = `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
      const dm = `${pad2(d.getDate())}.${pad2(d.getMonth() + 1)}`;
      if (span <= 86400 * 1.5) return hm;
      if (span <= 86400 * 8) return `${dm}\n${hm}`;
      return dm;
    });
  }

  function toggle(n, i) {
    hidden[n] = !hidden[n];
    plot?.setSeries(i + 1, { show: !hidden[n] });
  }

  onMount(() => {
    load();
    const ro = new ResizeObserver(() => plot?.setSize({ width: box.clientWidth, height: box.clientHeight }));
    ro.observe(box);
    const key = (e) => e.key === 'Escape' && onclose();
    window.addEventListener('keydown', key);
    return () => { ro.disconnect(); plot?.destroy(); window.removeEventListener('keydown', key); };
  });

  const fmt = (v) => (v == null ? '—' : v.toFixed(2));
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="back" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="modal panel">
    <div class="head">
      <div>
        <div class="t">{title}</div>
        <div class="faint mono s">{list.join(', ')}</div>
      </div>
      <div class="grow"></div>
      <div class="ranges">
        {#each rangesList as r}
          <button class="chip" class:on={range === r} onclick={() => { range = r; load(); }}>{names[r]}</button>
        {/each}
      </div>
      <button class="btn ghost icon" onclick={exportCSV} title={t('Скачать CSV за этот период')} disabled={!lastData?.[0]?.length}><Icon name="download" /></button>
      <button class="btn ghost icon" onclick={load} title={t('Обновить')}><Icon name="reload" class={loading ? 'spin' : ''} /></button>
      <button class="btn ghost icon" onclick={onclose} title={t('Закрыть')}><Icon name="close" /></button>
    </div>
    <div class="legend">
      {#each stats as s, i}
        <button class="lg" class:off={hidden[s.name]} onclick={() => toggle(s.name, i)}>
          <span class="sw" style="background:{s.color}"></span>
          <span class="nm">{s.name}</span>
          <span class="mono now">{fmtValue(items[s.name]?.s, items[s.name]?.p)} {unit}</span>
          <span class="mono faint">{t('мин')} {fmt(s.min)} {t('· ср')} {fmt(s.avg)} {t('· макс')} {fmt(s.max)}</span>
        </button>
      {/each}
    </div>
    <div class="plot" bind:this={box}>
      {#if err}<div class="err">{err}</div>{/if}
    </div>
    <div class="hint faint">{view.touch ? t('Ведите пальцем по графику, чтобы увидеть значения.') : t('Выделите участок мышью, чтобы приблизить. Двойной щелчок сбрасывает масштаб.')}</div>
  </div>
</div>

<style>
  .back { position: fixed; inset: 0; z-index: 50; background: var(--backdrop); backdrop-filter: blur(4px); display: grid; place-items: center; animation: fade-in var(--dur-med) var(--ease-out); }
  .modal { width: min(1200px, 94vw); height: min(720px, 88vh); display: flex; flex-direction: column; background: var(--surface); box-shadow: var(--shadow-pop); }
  .head { display: flex; align-items: center; gap: 10px; padding: 14px 16px 10px; flex-wrap: wrap; }
  .t { font-size: 16px; font-weight: 700; }
  .s { font-size: 11px; max-width: 420px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ranges { display: flex; gap: 5px; flex-wrap: wrap; }
  .legend { display: flex; flex-wrap: wrap; gap: 6px 14px; padding: 0 16px 8px; align-items: center; }
  .lg { display: flex; align-items: center; gap: 8px; border: 0; background: transparent; padding: 3px 6px; border-radius: 6px; font-size: 12px; color: var(--text-2); }
  .lg:hover { background: var(--surface-hover); }
  .lg.off { opacity: 0.4; }
  .sw { width: 10px; height: 10px; border-radius: 3px; }
  .now { color: var(--text); font-weight: 600; white-space: nowrap; }
  .plot { flex: 1; min-height: 0; margin: 0 8px; position: relative; }
  .err { position: absolute; inset: 0; display: grid; place-items: center; color: var(--text-muted); text-align: center; padding: 20px; }
  .hint { font-size: 11px; padding: 6px 16px 12px; }
  @media (max-width: 760px) {
    .modal { width: 100vw; height: 100%; border-radius: 0; border: 0; }
    .head { padding: 10px 10px 8px; }
    .head > div:first-child { flex: 1 1 calc(100% - 130px); min-width: 0; }
    .grow { display: none; }
    .ranges { order: 5; width: 100%; flex-wrap: nowrap; overflow-x: auto; padding-bottom: 2px; }
    .legend { padding: 0 10px 6px; }
    .plot { margin: 0 2px; }
    .hint { padding: 6px 10px 10px; }
  }
</style>
