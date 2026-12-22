<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { items, app, toast } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
  import Card from './Card.svelte';
  import ChartModal from './ChartModal.svelte';
  import { seriesColors } from '../lib/theme.svelte.js';
  import { t } from '../lib/i18n.js';

  let data = $state(null);
  let error = $state('');
  let loading = $state(false);
  let q = $state('');
  let collapsed = $state(JSON.parse(localStorage.getItem('sh.collapsed') || '{}'));
  let chart = $state(null);
  let searchEl = $state();

  // favourite cards (by item) are gathered in a block at the top of the page
  let fav = $state(JSON.parse(localStorage.getItem('sh.fav') || '[]'));
  const favSet = $derived(new Set(fav));
  function togglePin(card) {
    fav = favSet.has(card.item) ? fav.filter((x) => x !== card.item) : [...fav, card.item];
    localStorage.setItem('sh.fav', JSON.stringify(fav));
  }

  const colors = $derived(seriesColors().slice(0, 6));

  async function load() {
    loading = true; error = '';
    try {
      const r = await api.get('/api/oh/dashboard');
      r.blocks = r.blocks || [];
      for (const k in r.items || {}) items[k] = r.items[k];
      data = r;
    } catch (e) {
      if (data) toast(e.message, 'error'); // keep the page that is already there
      else error = e.message;
    }
    loading = false;
  }

  const blocks = $derived.by(() => {
    if (!data) return [];
    const s = q.trim().toLowerCase();
    const all = data.blocks.map((b, i) => ({ ...b, key: (b.title || 'block') + '#' + i }));
    if (fav.length) {
      const seen = new Set();
      const cards = [];
      for (const item of fav) {
        for (const b of data.blocks) {
          const c = b.cards.find((c) => c.item === item);
          if (c && !seen.has(item)) { seen.add(item); cards.push({ ...c, title: c.title && b.title ? `${c.title} · ${b.title.split(' ')[0]}` : c.title }); }
        }
      }
      if (cards.length) all.unshift({ title: t('Избранное'), cards, key: '★fav', fav: true });
    }
    return all
      .map((b) => (!s || (b.title || '').toLowerCase().includes(s) ? b
        : { ...b, cards: b.cards.filter((c) => (c.title + ' ' + c.item).toLowerCase().includes(s)) }))
      .filter((b) => b.cards.length);
  });

  // masonry: blocks go into the currently shortest column, so no gaps appear
  let gridW = $state(1200);
  let heights = $state({}); // real block heights, measured after render

  // Svelte action: report the block's real height whenever it changes
  function measure(node, key) {
    const ro = new ResizeObserver(() => {
      const h = node.offsetHeight;
      if (h && Math.abs((heights[key] || 0) - h) > 1) heights[key] = h;
    });
    ro.observe(node);
    return { update(k) { key = k; }, destroy() { ro.disconnect(); } };
  }
  const columns = $derived.by(() => {
    const n = Math.max(1, Math.floor((gridW + 14) / (540 + 14)));
    const cols = Array.from({ length: n }, () => ({ h: 0, blocks: [] }));
    blocks.forEach((b, bi) => {
      let h = heights[b.key] || 52;
      if (!heights[b.key] && !collapsed[b.key]) {
        let rows = 0, used = 4;
        for (const c of b.cards) {
          const sp = span(c.width);
          if (used + sp > 4) { rows++; used = 0; }
          used += sp;
        }
        h += rows * 113;
      }
      const col = cols.reduce((a, c) => (c.h < a.h ? c : a), cols[0]);
      col.blocks.push({ b, bi });
      col.h += h + 14;
    });
    return cols;
  });

  // openHAB column width (percent) -> columns out of 4
  const plural = (n, one, few, many) => {
    const a = n % 10, b = n % 100;
    return a === 1 && b !== 11 ? one : a >= 2 && a <= 4 && (b < 12 || b > 14) ? few : many;
  };

  const span = (w) => {
    const p = parseFloat(w);
    if (!p) return 2;
    return Math.min(4, Math.max(1, Math.round(p / 25)));
  };

  function toggle(key) {
    collapsed[key] = !collapsed[key];
    localStorage.setItem('sh.collapsed', JSON.stringify(collapsed));
  }
  function setAll(v) {
    for (const b of blocks) collapsed[b.key] = v;
    localStorage.setItem('sh.collapsed', JSON.stringify(collapsed));
  }

  function open(card) {
    const list = card.analyzer?.length ? card.analyzer : [card.trend || card.item];
    chart = { title: card.title || card.item, list, unit: card.footer };
  }

  // openHAB came back after a break: fetch the page again, the values may be stale
  // (or for the first time, if it was away when the dashboard was opened)
  let wasOnline = app.openhab;
  $effect(() => {
    const on = app.openhab;
    if (on && !wasOnline && (data || error)) load();
    wasOnline = on;
  });

  onMount(() => {
    load();
    // "/" jumps to the search field, Esc clears it
    const key = (e) => {
      if (e.key === '/' && !e.ctrlKey && !e.metaKey && !/INPUT|TEXTAREA|SELECT/.test(document.activeElement?.tagName)) {
        e.preventDefault(); searchEl?.focus();
      } else if (e.key === 'Escape' && document.activeElement === searchEl) { q = ''; searchEl.blur(); }
    };
    window.addEventListener('keydown', key);
    return () => window.removeEventListener('keydown', key);
  });
</script>

<div class="wrap">
  <div class="page-head">
    <div>
      <h1>{data?.title || t('Дашборд')}</h1>
      <div class="sub">
        {#if data}{data.blocks.length} {plural(data.blocks.length, t('блок'), t('блока'), t('блоков'))} {t('· страница')} <span class="mono">{data.page}</span>
          {#if !app.openhab}<span class="badge err">{t('openHAB не отвечает: значения могут быть устаревшими')}</span>{/if}
        {:else}openHAB{/if}
      </div>
    </div>
    <div class="grow"></div>
    <div class="search dsearch">
      <Icon name="search" size={15} />
      <input class="input" placeholder={t('Поиск устройства или значения')} bind:value={q} bind:this={searchEl} />
      {#if q}<button class="clear" title={t('Очистить (Esc)')} onclick={() => { q = ''; searchEl?.focus(); }}><Icon name="close" size={13} /></button>
      {:else}<kbd class="kbd">/</kbd>{/if}
    </div>
    <button class="btn icon" title={t('Свернуть все')} onclick={() => setAll(true)}><Icon name="collapse" /></button>
    <button class="btn icon" title={t('Развернуть все')} onclick={() => setAll(false)}><Icon name="expand" /></button>
    <button class="btn" onclick={load} disabled={loading}><Icon name="reload" class={loading ? 'spin' : ''} /> {t('Обновить')}</button>
    <button class="btn primary" onclick={() => (app.view = 'wizard')}><Icon name="plus" /> {t('Устройство')}</button>
  </div>

  <div class="scroll">
    {#if error}
      <div class="empty">
        <Icon name="warning" size={28} />
        <div>{t('Не удалось загрузить страницу openHAB')}<br /><span class="faint mono">{error}</span></div>
        <button class="btn" onclick={() => (app.view = 'settings')}>{t('Проверить настройки')}</button>
      </div>
    {:else if !data}
      <div class="grid">
        {#each Array(6) as _}<div class="block panel skel"></div>{/each}
      </div>
    {:else if !blocks.length}
      <div class="empty">{t('Ничего не найдено')}</div>
    {:else}
      <div class="grid" bind:clientWidth={gridW}>
        {#each columns as col, ci (ci)}
          <div class="col">
            {#each col.blocks as { b, bi } (b.key)}
              <section class="block panel" class:favb={b.fav} use:measure={b.key}>
                <button class="bh" onclick={() => toggle(b.key)}>
                  <Icon name={collapsed[b.key] ? 'chevronRight' : 'chevronDown'} size={14} />
                  {#if b.fav}<Icon name="pin" size={13} class="favicon" />{/if}
                  <span class="bt">{b.title || t('Без названия')}</span>
                  <span class="badge gray">{b.cards.length}</span>
                </button>
                {#if !collapsed[b.key]}
                  <div class="cards">
                    {#each b.cards as c, k (c.item + k)}
                      <div style="grid-column: span {span(c.width)}">
                        <Card card={c} color={colors[(bi + k) % colors.length]} onopen={open} pinned={favSet.has(c.item)} onpin={togglePin} />
                      </div>
                    {/each}
                  </div>
                {/if}
              </section>
            {/each}
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>

{#if chart}
  <ChartModal title={chart.title} list={chart.list} unit={chart.unit} onclose={() => (chart = null)} />
{/if}

<style>
  .wrap { display: flex; flex-direction: column; height: 100%; }
  .scroll { flex: 1; overflow: auto; padding: 4px 26px 26px; }
  .grid { display: flex; gap: 14px; align-items: flex-start; }
  .col { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 14px; }
  .block { padding: 6px 10px 12px; animation: fade-in var(--dur-med) var(--ease-out); }
  .skel { height: 170px; opacity: .5; flex: 1; }
  .bh { display: flex; align-items: center; gap: 8px; width: 100%; padding: 6px 4px 10px; border: 0; background: transparent; color: var(--text-muted); text-align: left; }
  .bt { color: var(--text); font-weight: 650; font-size: 14px; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cards { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
  .cards > div { min-width: 0; }
  .dsearch { width: 280px; }
  .dsearch .input { padding-right: 34px; }
  .kbd, .clear { position: absolute; right: 8px; }
  .kbd { font: 11px var(--font-mono); color: var(--text-faint); border: 1px solid var(--line-strong); border-radius: 5px; padding: 0 6px; line-height: 18px; pointer-events: none; }
  .clear { width: 22px; height: 22px; display: grid; place-items: center; border: 0; border-radius: 6px; background: transparent; color: var(--text-faint); }
  @media (pointer: coarse) { .kbd { display: none; } }
  .clear:hover { background: var(--surface-hover); color: var(--text); }
  .clear :global(svg) { position: static; }
  .favb { border-color: var(--accent-soft-line); background: linear-gradient(180deg, var(--accent-soft), transparent 120px), color-mix(in srgb, var(--surface) 88%, transparent); }
  .bh :global(.favicon) { color: var(--accent-text); }
  .sub .badge { margin-left: 6px; }
  @media (max-width: 760px) {
    .scroll { padding: 4px 10px 16px; }
    .dsearch { order: 10; width: 100%; }
    .grid, .col { gap: 10px; }
  }
</style>
