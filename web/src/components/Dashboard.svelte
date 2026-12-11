<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { items, app } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
  import Card from './Card.svelte';
  import ChartModal from './ChartModal.svelte';

  let data = $state(null);
  let error = $state('');
  let loading = $state(false);
  let q = $state('');
  let collapsed = $state(JSON.parse(localStorage.getItem('sh.collapsed') || '{}'));
  let chart = $state(null);

  const colors = ['#a98bff', '#4cc3e8', '#f0c38a', '#4cc38a', '#ff8a97', '#e5a13a'];

  async function load() {
    loading = true; error = '';
    try {
      const r = await api.get('/api/oh/dashboard');
      r.blocks = r.blocks || [];
      for (const k in r.items || {}) items[k] = r.items[k];
      data = r;
    } catch (e) {
      error = e.message;
    }
    loading = false;
  }

  const blocks = $derived.by(() => {
    if (!data) return [];
    const s = q.trim().toLowerCase();
    return data.blocks
      .map((b, i) => ({ ...b, key: (b.title || 'block') + '#' + i }))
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

  onMount(load);
</script>

<div class="wrap">
  <div class="page-head">
    <div>
      <h1>{data?.title || 'Дашборд'}</h1>
      <div class="sub">
        {#if data}{data.blocks.length} блоков · страница <span class="mono">{data.page}</span>{:else}openHAB{/if}
      </div>
    </div>
    <div class="grow"></div>
    <div class="search dsearch">
      <Icon name="search" size={15} />
      <input class="input" placeholder="Поиск устройства или значения" bind:value={q} />
    </div>
    <button class="btn icon" title="Свернуть все" onclick={() => setAll(true)}><Icon name="collapse" /></button>
    <button class="btn icon" title="Развернуть все" onclick={() => setAll(false)}><Icon name="expand" /></button>
    <button class="btn" onclick={load} disabled={loading}><Icon name="reload" class={loading ? 'spin' : ''} /> Обновить</button>
    <button class="btn primary" onclick={() => (app.view = 'wizard')}><Icon name="plus" /> Устройство</button>
  </div>

  <div class="scroll">
    {#if error}
      <div class="empty">
        <Icon name="warning" size={28} />
        <div>Не удалось загрузить страницу openHAB<br /><span class="faint mono">{error}</span></div>
        <button class="btn" onclick={() => (app.view = 'settings')}>Проверить настройки</button>
      </div>
    {:else if !data}
      <div class="grid">
        {#each Array(6) as _}<div class="block panel skel"></div>{/each}
      </div>
    {:else if !blocks.length}
      <div class="empty">Ничего не найдено</div>
    {:else}
      <div class="grid" bind:clientWidth={gridW}>
        {#each columns as col, ci (ci)}
          <div class="col">
            {#each col.blocks as { b, bi } (b.key)}
              <section class="block panel" use:measure={b.key}>
                <button class="bh" onclick={() => toggle(b.key)}>
                  <Icon name={collapsed[b.key] ? 'chevronRight' : 'chevronDown'} size={14} />
                  <span class="bt">{b.title || 'Без названия'}</span>
                  <span class="badge gray">{b.cards.length}</span>
                </button>
                {#if !collapsed[b.key]}
                  <div class="cards">
                    {#each b.cards as c, k (c.item + k)}
                      <div style="grid-column: span {span(c.width)}">
                        <Card card={c} color={colors[(bi + k) % colors.length]} onopen={open} />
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
  @media (max-width: 760px) {
    .scroll { padding: 4px 10px 16px; }
    .dsearch { order: 10; width: 100%; }
    .grid, .col { gap: 10px; }
  }
</style>
