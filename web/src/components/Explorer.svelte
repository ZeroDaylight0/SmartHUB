<script>
  import { onMount, tick } from 'svelte';
  import uPlot from 'uplot';
  import { api, timeAgo, copy } from '../lib/api.js';
  import { app, mqtt, mqttTick, loadTopics, onReconnect, toast } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
  import { tooltipPlugin } from '../lib/tooltip.js';
  import { theme, chartTheme, seriesColors } from '../lib/theme.svelte.js';
  import { t, locale } from '../lib/i18n.js';

  const ROW = 26;
  let q = $state('');
  let onlyRetained = $state(false);
  let expanded = $state(JSON.parse(localStorage.getItem('sh.mqx') || '{}'));
  let selected = $state('');
  let detail = $state(null);
  let viewMode = $state('pretty');
  let scrollTop = $state(0);
  let viewH = $state(600);
  let rows = $state([]);
  let total = $state(0);
  let paused = $state(false);
  let pub = $state({ topic: '', payload: '', qos: 0, retain: false });
  let pubOpen = $state(false);
  let lastBuild = 0;
  let pending = false;

  function saveExpanded() { localStorage.setItem('sh.mqx', JSON.stringify(expanded)); }

  // ---------- tree ----------
  function build() {
    const s = q.trim().toLowerCase();
    const root = { children: new Map(), n: 0 };
    let count = 0;
    const now = Date.now();
    for (const [t, m] of mqtt.topics) {
      if (onlyRetained && !m.r) continue;
      if (s && !t.toLowerCase().includes(s) && !(m.p || '').toLowerCase().includes(s)) continue;
      count++;
      const parts = t.split('/');
      let node = root;
      let path = '';
      for (let i = 0; i < parts.length; i++) {
        path = i ? path + '/' + parts[i] : parts[i];
        let ch = node.children.get(parts[i]);
        if (!ch) { ch = { name: parts[i], path, children: new Map(), n: 0, ts: 0 }; node.children.set(parts[i], ch); }
        ch.n++;
        if (m.ts > ch.ts) ch.ts = m.ts;
        node = ch;
      }
      node.msg = m;
    }
    total = count;
    const out = [];
    const walk = (node, depth) => {
      const kids = [...node.children.values()].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
      for (const c of kids) {
        const hasKids = c.children.size > 0;
        const open = s ? true : !!expanded[c.path];
        out.push({ path: c.path, name: c.name || t('(пусто)'), depth, hasKids, open, n: c.n, msg: c.msg, fresh: !!c.msg && now - c.msg.ts < 900 });
        if (hasKids && open) walk(c, depth + 1);
      }
    };
    walk(root, 0);
    rows = out;
    lastBuild = Date.now();
  }

  function schedule() {
    if (paused || pending) return;
    const wait = Math.max(0, 400 - (Date.now() - lastBuild));
    pending = true;
    setTimeout(() => { pending = false; build(); }, wait);
  }

  $effect(() => { mqttTick.v; schedule(); });
  $effect(() => { q; onlyRetained; build(); });

  const visible = $derived.by(() => {
    const start = Math.max(0, Math.floor(scrollTop / ROW) - 10);
    const end = Math.min(rows.length, Math.ceil((scrollTop + viewH) / ROW) + 10);
    return { start, items: rows.slice(start, end) };
  });

  function toggle(r) {
    if (!r.hasKids) return;
    expanded[r.path] = !expanded[r.path];
    saveExpanded();
    build();
  }

  function select(r) {
    selected = r.path;
    if (r.hasKids && !r.msg) toggle(r);
    loadDetail();
  }

  function expandAll(v) {
    if (v) for (const t of mqtt.topics.keys()) { const p = t.split('/'); for (let i = 1; i < p.length; i++) expanded[p.slice(0, i).join('/')] = true; }
    else expanded = {};
    saveExpanded();
    build();
  }

  // ---------- detail ----------
  let chartBox = $state();
  let chart;
  async function loadDetail() {
    if (!selected) return;
    const t = selected;
    let d;
    try { d = await api.get('/api/mqtt/topic?t=' + encodeURIComponent(t)); } catch { return; }
    if (t !== selected) return; // another topic was picked meanwhile
    detail = d;
    if (!pubOpen) pub.topic = selected;
    await tick();
    drawChart();
  }

  let chartTopic = '';
  function drawChart() {
    if (!chartBox || !detail?.hist || detail.hist.length < 2) { chart?.destroy(); chart = null; return; }
    const xs = detail.hist.map((p) => p.t), ys = detail.hist.map((p) => p.v);
    // same topic, same chart: only new data, so the cursor and tooltip stay where they are
    if (chart && chartTopic === selected && chart.root.parentNode === chartBox) { chart.setData([xs, ys]); return; }
    chart?.destroy();
    chartTopic = selected;
    const ct = chartTheme(), col = seriesColors()[0];
    const axis = { stroke: ct.axis, grid: { stroke: ct.grid }, ticks: { stroke: ct.grid }, font: '10px Onest Variable' };
    chart = new uPlot({
      width: chartBox.clientWidth, height: 150, scales: { x: { time: true } },
      cursor: { points: { size: 6 } },
      axes: [{ ...axis, values: (u, sp) => sp.map((t) => new Date(t * 1000).toLocaleTimeString(locale)) }, { ...axis, size: 48 }],
      series: [{}, { label: selected, stroke: col, width: 1.6, fill: col + '22' }],
      plugins: [tooltipPlugin({ fmt: (v) => String(+v.toFixed(3)) })],
    }, [xs, ys], chartBox);
  }

  // a new theme needs new axis colours: draw the chart again
  $effect(() => { theme.dark; if (chart) { chart.destroy(); chart = null; drawChart(); } });

  // the chart follows its box: window resize, zoom, side panel
  $effect(() => {
    if (!chartBox) return;
    const ro = new ResizeObserver(() => chart && chartBox.clientWidth && chart.setSize({ width: chartBox.clientWidth, height: 150 }));
    ro.observe(chartBox);
    return () => ro.disconnect();
  });

  // live refresh of the selected topic
  onMount(() => {
    loadTopics().then(build).catch((e) => toast(e.message, 'error'));
    const fn = (u) => { if (selected && u.some((x) => x.t === selected)) loadDetail(); };
    mqtt.listeners.add(fn);
    const off = onReconnect(() => { loadTopics().then(loadDetail).catch(() => {}); });
    const iv = setInterval(() => { if (detail) detail = { ...detail }; }, 5000);
    return () => { off(); mqtt.listeners.delete(fn); clearInterval(iv); chart?.destroy(); };
  });

  function parsed(p) {
    try { const v = JSON.parse(p); return typeof v === 'object' && v !== null ? v : null; } catch { return null; }
  }

  function highlight(obj) {
    const json = JSON.stringify(obj, null, 2);
    return json.replace(/&/g, '&amp;').replace(/</g, '&lt;')
      .replace(/("(?:\\.|[^"\\])*")(\s*:)?|\b(true|false|null)\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g, (m, str, colon, kw) => {
        if (str) return colon ? `<span class="k">${str}</span>${colon}` : `<span class="s">${str}</span>`;
        if (kw) return `<span class="b">${m}</span>`;
        return `<span class="n">${m}</span>`;
      });
  }

  async function publish() {
    try {
      await api.post('/api/mqtt/publish', pub);
      toast(t('Отправлено в ') + pub.topic, 'ok');
    } catch (e) { toast(e.message, 'error'); }
  }

  async function clearRetained(subtree) {
    if (!confirm(subtree ? t('Удалить все retained-сообщения в {0}/… ?', selected) : t('Удалить retained-сообщение {0}?', selected))) return;
    try {
      const r = await api.post('/api/mqtt/clear', { topic: selected, subtree });
      toast(t('Удалено retained: {0}', r.cleared), 'ok');
    } catch (e) { toast(e.message, 'error'); }
  }

  function formatPayload() {
    const v = parsed(pub.payload);
    if (v) pub.payload = JSON.stringify(v, null, 2);
  }

  async function doCopy(text) { if (await copy(text)) toast(t('Скопировано'), 'ok', 1500); }
</script>

<div class="wrap">
  <div class="page-head">
    <div>
      <h1>MQTT Explorer</h1>
      <div class="sub"><span class="dot {app.mqtt ? 'ok' : 'err'}"></span>&nbsp; {app.config?.mqtt?.host}:{app.config?.mqtt?.port} · {mqtt.topics.size} {t('топиков ·')} {app.rate} {t('сообщ./с')}</div>
    </div>
    <div class="grow"></div>
    <button class="btn" class:primary={paused} onclick={() => { paused = !paused; if (!paused) build(); }}>
      <Icon name={paused ? 'pulse' : 'clock'} /> {paused ? t('Продолжить') : t('Пауза')}
    </button>
    <button class="btn" onclick={() => { pubOpen = !pubOpen; }}><Icon name="send" /> {t('Публикация')}</button>
  </div>

  <div class="body">
    <div class="left panel">
      <div class="tools">
        <div class="search grow">
          <Icon name="search" size={15} />
          <input class="input" placeholder={t('Поиск по топику или значению')} bind:value={q} />
        </div>
        <button class="chip" class:on={onlyRetained} onclick={() => (onlyRetained = !onlyRetained)}>retained</button>
        <button class="btn sm icon ghost" title={t('Развернуть всё')} onclick={() => expandAll(true)}><Icon name="expand" size={14} /></button>
        <button class="btn sm icon ghost" title={t('Свернуть всё')} onclick={() => expandAll(false)}><Icon name="collapse" size={14} /></button>
      </div>
      <div class="count faint">{q ? t('Найдено: {0}', total) : t('Всего: {0}', total)}</div>
      <div class="tree" bind:clientHeight={viewH} onscroll={(e) => (scrollTop = e.currentTarget.scrollTop)}>
        <div style="height:{rows.length * ROW}px;position:relative">
          {#each visible.items as r, i (r.path)}
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
            <div class="row" class:sel={selected === r.path} class:fresh={r.fresh}
              style="top:{(visible.start + i) * ROW}px;padding-left:{8 + r.depth * 16}px"
              onclick={() => select(r)}>
              <span class="tw" onclick={(e) => { e.stopPropagation(); toggle(r); }}>
                {#if r.hasKids}<Icon name={r.open ? 'chevronDown' : 'chevronRight'} size={12} />{/if}
              </span>
              <span class="nm">{r.name}</span>
              {#if r.msg}<span class="pv mono">= {r.msg.p}</span>{/if}
              {#if r.hasKids}<span class="cn mono">{r.n}</span>{/if}
            </div>
          {/each}
        </div>
        {#if !rows.length}
          <div class="empty">{app.mqtt ? (q ? t('Ничего не найдено') : t('Ждём сообщения…')) : t('Нет связи с брокером')}</div>
        {/if}
      </div>
    </div>

    <div class="right">
      {#if pubOpen}
        <div class="panel box">
          <div class="bh"><Icon name="send" /> {t('Публикация')}</div>
          <div class="pubrow">
            <input class="input mono" placeholder={t('топик')} bind:value={pub.topic} />
            <select class="input" style="width:90px" bind:value={pub.qos}>
              <option value={0}>QoS 0</option><option value={1}>QoS 1</option><option value={2}>QoS 2</option>
            </select>
            <label class="check"><input type="checkbox" bind:checked={pub.retain} /> retain</label>
          </div>
          <textarea class="input" rows="4" placeholder={t('сообщение')} bind:value={pub.payload}></textarea>
          <div class="pubrow">
            <button class="btn sm" onclick={formatPayload}>{t('Форматировать JSON')}</button>
            <div class="grow"></div>
            <button class="btn primary" onclick={publish} disabled={!pub.topic}><Icon name="send" /> {t('Отправить')}</button>
          </div>
        </div>
      {/if}

      {#if !detail}
        <div class="panel box empty pick">
          <Icon name="tree" size={30} />
          <div class="pt">{t('Выберите топик слева')}</div>
          <div class="faint small">{t('Здесь появится его значение, история за сеанс и сравнение с прошлым сообщением.')}<br />{t('Числовые топики рисуются графиком.')}</div>
        </div>
      {:else}
        <div class="panel box">
          <div class="topic">
            <span class="mono path">{detail.t}</span>
            <button class="btn sm icon ghost" title={t('Копировать топик')} onclick={() => doCopy(detail.t)}><Icon name="copy" size={14} /></button>
          </div>
          {#if detail.missing}
            <div class="faint">{t('У этого узла нет собственного сообщения, только вложенные топики.')}</div>
          {:else}
            <div class="meta">
              {#if detail.r}<span class="badge">retained</span>{/if}
              <span class="badge gray">QoS {detail.q}</span>
              <span class="badge gray">{detail.n} {t('сообщ.')}</span>
              <span class="faint">{timeAgo(detail.ts)} · {new Date(detail.ts).toLocaleTimeString(locale)}</span>
              <div class="grow"></div>
              <div class="seg">
                <button class:on={viewMode === 'pretty'} onclick={() => (viewMode = 'pretty')}>{t('Красиво')}</button>
                <button class:on={viewMode === 'raw'} onclick={() => (viewMode = 'raw')}>{t('Текст')}</button>
                <button class:on={viewMode === 'diff'} onclick={() => (viewMode = 'diff')}>{t('Сравнить')}</button>
              </div>
              <button class="btn sm icon ghost" title={t('Копировать значение')} onclick={() => doCopy(detail.p)}><Icon name="copy" size={14} /></button>
            </div>
            {#if viewMode === 'diff'}
              <div class="diff">
                <div><div class="faint cap">{t('Предыдущее')}</div><pre class="code">{detail.prev || '—'}</pre></div>
                <div><div class="faint cap">{t('Текущее')}</div><pre class="code">{detail.p}</pre></div>
              </div>
            {:else if viewMode === 'pretty' && parsed(detail.p)}
              <pre class="code">{@html highlight(parsed(detail.p))}</pre>
            {:else}
              <pre class="code">{detail.p}</pre>
            {/if}
          {/if}
          <div class="acts">
            <button class="btn sm" onclick={() => { pub.topic = detail.t; pub.payload = detail.p || ''; pub.retain = !!detail.r; pubOpen = true; }}><Icon name="send" size={14} /> {t('Отправить похожее')}</button>
            {#if detail.r}<button class="btn sm danger" onclick={() => clearRetained(false)}><Icon name="trash" size={14} /> {t('Удалить retained')}</button>{/if}
            <button class="btn sm danger" onclick={() => clearRetained(true)}><Icon name="trash" size={14} /> {t('Удалить retained во вложенных')}</button>
          </div>
        </div>
        {#if detail.hist?.length > 1}
          <div class="panel box">
            <div class="bh"><Icon name="chart" /> {t('История за сеанс')} <span class="faint">({detail.hist.length} {t('точек)')}</span></div>
            <div bind:this={chartBox} class="chart"></div>
          </div>
        {/if}
      {/if}
    </div>
  </div>
</div>

<style>
  .wrap { display: flex; flex-direction: column; height: 100%; }
  .body { flex: 1; min-height: 0; display: grid; grid-template-columns: minmax(380px, 46%) minmax(0, 1fr); gap: 14px; padding: 0 26px 22px; }
  .left { display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
  .tools { display: flex; gap: 8px; align-items: center; padding: 10px; border-bottom: 1px solid var(--line); }
  .count { font-size: 11px; padding: 6px 12px 2px; }
  .tree { flex: 1; overflow: auto; position: relative; }
  .row { position: absolute; left: 0; right: 0; height: 26px; display: flex; align-items: center; gap: 6px; padding-right: 10px; cursor: pointer; white-space: nowrap; border-radius: 6px; margin: 0 4px; transition: background 0.6s; }
  .row:hover { background: var(--surface-hover); }
  .row.sel { background: var(--selected); box-shadow: inset 2px 0 0 var(--accent); }
  .row.fresh .pv { color: var(--accent-text); transition: none; }
  .pv { transition: color 0.8s; }
  .tw { width: 14px; display: grid; place-items: center; color: var(--text-faint); flex: none; }
  .nm { color: var(--text); }
  .pv { color: var(--text-muted); font-size: 11.5px; overflow: hidden; text-overflow: ellipsis; min-width: 0; flex: 1; }
  .cn { margin-left: auto; font-size: 10.5px; color: var(--accent-text); background: var(--accent-soft); padding: 1px 6px; border-radius: 999px; }
  .right { display: flex; flex-direction: column; gap: 14px; overflow: auto; min-height: 0; }
  .box { padding: 14px; display: flex; flex-direction: column; gap: 10px; }
  .pick { flex: 1; justify-content: center; align-items: center; min-height: 240px; border-style: dashed; background: transparent; }
  .pick :global(svg) { color: var(--accent-text); opacity: .8; }
  .pick .pt { color: var(--text); font-weight: 600; font-size: 14px; }
  .small { font-size: 12px; line-height: 1.6; }
  .bh { display: flex; align-items: center; gap: 8px; font-weight: 650; }
  .topic { display: flex; align-items: center; gap: 6px; }
  .path { font-size: 14px; font-weight: 600; word-break: break-all; }
  .meta { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .seg { display: flex; background: var(--bg-sunken); border: 1px solid var(--line-strong); border-radius: 8px; padding: 2px; }
  .seg button { border: 0; background: transparent; padding: 4px 10px; border-radius: 6px; color: var(--text-muted); font-size: 12px; }
  .seg button.on { background: var(--accent); color: #fff; }
  .code { margin: 0; padding: 12px; background: var(--bg-sunken); border: 1px solid var(--line); border-radius: var(--radius-md); font-family: var(--font-mono); font-size: 12px; white-space: pre-wrap; word-break: break-all; max-height: 46vh; overflow: auto; user-select: text; }
  .code :global(.k) { color: var(--code-key); }
  .code :global(.s) { color: var(--code-str); }
  .code :global(.n) { color: var(--code-num); }
  .code :global(.b) { color: var(--code-bool); }
  .diff { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .cap { font-size: 11px; margin-bottom: 4px; }
  .acts { display: flex; gap: 8px; flex-wrap: wrap; }
  .pubrow { display: flex; gap: 8px; align-items: center; }
  .chart { width: 100%; min-width: 0; overflow: visible; }
  @media (max-width: 760px) {
    .body { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(260px, 45%) auto; overflow: auto; padding: 0 10px 12px; gap: 10px; }
    .right { overflow: visible; }
    .diff { grid-template-columns: minmax(0, 1fr); }
    .tools { flex-wrap: wrap; }
    .tools .search { flex: 1 1 100%; }
    .tools .chip { margin-right: auto; }
    .pubrow { flex-wrap: wrap; }
    .pubrow > .input.mono { flex: 1 1 100%; }
    .pubrow .grow { display: none; }
    .pubrow .btn { flex: 1; }
    .acts .btn { flex: 1 1 auto; }
  }
</style>
