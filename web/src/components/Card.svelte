<script>
  import { onMount } from 'svelte';
  import { app, items } from '../lib/store.svelte.js';
  import { fmtValue } from '../lib/api.js';
  import { sparkHistory } from '../lib/history.js';
  import Icon from './Icon.svelte';
  import Spark from './Spark.svelte';
  import { t } from '../lib/i18n.js';

  let { card, color, onopen, pinned = false, onpin } = $props();
  let el;
  let spark = $state([]);
  let visible = false;

  const it = $derived(items[card.item]);
  const value = $derived(fmtValue(it?.s, it?.p));
  const missing = $derived(!it || it.s === 'NULL' || it.s === 'UNDEF');
  const trend = $derived(card.trend || card.item);

  // change over the sparkline period (24 h), in the same precision as the value
  const delta = $derived.by(() => {
    if (missing || spark.length < 2 || trend !== card.item) return null;
    const now = parseFloat(it.s);
    if (!Number.isFinite(now)) return null;
    const d = now - spark[0][1];
    const shown = fmtValue(String(Math.abs(d)), it?.p);
    if (!parseFloat(shown)) return null;
    return { up: d > 0, text: shown };
  });

  // a short glow when a new value arrives
  let flash = $state(false);
  let last;
  let flashTimer;
  $effect(() => {
    const s = it?.s;
    if (last !== undefined && s !== last) {
      flash = false;
      requestAnimationFrame(() => (flash = true));
      clearTimeout(flashTimer);
      flashTimer = setTimeout(() => (flash = false), 900);
    }
    last = s;
  });

  async function load() {
    spark = await sparkHistory(trend);
  }

  // no history yet because openHAB was away: try again as soon as it is back
  let wasOnline = app.openhab;
  $effect(() => {
    const on = app.openhab;
    if (on && !wasOnline && visible) load();
    wasOnline = on;
  });

  onMount(() => {
    const io = new IntersectionObserver((e) => {
      if (e[0].isIntersecting && !visible) { visible = true; load(); }
      else if (!e[0].isIntersecting) visible = false;
    }, { rootMargin: '200px' });
    io.observe(el);
    const iv = setInterval(() => visible && load(), 300_000);
    return () => { io.disconnect(); clearInterval(iv); clearTimeout(flashTimer); };
  });
</script>

<div bind:this={el} class="card" class:missing class:flash>
  <button class="hit" onclick={() => onopen(card)} title={t('{0} · открыть график', card.item)} aria-label={t('{0}: график', card.title || card.item)}></button>
  <div class="top">
    <span class="title">{card.title || it?.l || card.item}</span>
    {#if onpin}
      <button class="pin" class:on={pinned} onclick={() => onpin(card)} title={pinned ? t('Убрать из избранного') : t('В избранное')} aria-pressed={pinned}>
        <Icon name="pin" size={13} />
      </button>
    {/if}
  </div>
  <div class="val">
    <span class="num mono" style="color:{missing ? '' : 'var(--text)'}">{value}</span>
    {#if card.footer}<span class="unit">{card.footer}</span>{/if}
    {#if delta}<span class="delta mono" title={t('Изменение за сутки')}>{delta.up ? '▲' : '▼'} {delta.text}</span>{/if}
  </div>
  <div class="sp"><Spark data={spark} {color} height={38} /></div>
</div>

<style>
  .card {
    position: relative; display: flex; flex-direction: column; gap: 2px; width: 100%; min-width: 0;
    padding: 12px 14px 0; text-align: left; overflow: hidden;
    border: 1px solid var(--line); border-radius: var(--radius-md);
    background: var(--surface-2);
    transition: border-color var(--dur-fast), transform var(--dur-fast), background var(--dur-fast), box-shadow .6s;
  }
  .card:hover { border-color: var(--line-focus); background: var(--surface-hover); }
  .card:has(.hit:active) { transform: translateY(1px); }
  .card:has(.hit:focus-visible) { outline: 2px solid var(--accent); outline-offset: 2px; }
  .card.flash { box-shadow: inset 0 0 0 1px var(--accent-soft-line), 0 0 18px -6px rgb(123 76 245 / 0.55); transition: box-shadow 0s; }
  /* the whole card is one big button; the pin sits above it */
  .hit { position: absolute; inset: 0; z-index: 1; border: 0; background: transparent; padding: 0; border-radius: inherit; }
  .hit:focus-visible { outline: none; }
  .top { display: flex; align-items: center; gap: 6px; min-width: 0; min-height: 18px; }
  .title { color: var(--text-muted); font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; flex: 1; min-width: 0; }
  .pin { position: relative; z-index: 2; flex: none; width: 22px; height: 22px; margin: -3px -6px -3px 0; display: grid; place-items: center;
    border: 0; border-radius: 6px; background: transparent; color: var(--text-faint); opacity: 0; transition: opacity var(--dur-fast), color var(--dur-fast), background var(--dur-fast); }
  .card:hover .pin, .pin:focus-visible, .pin.on { opacity: 1; }
  .pin:hover { background: var(--surface-2); color: var(--text); }
  .pin.on { color: var(--accent-text); }
  @media (pointer: coarse) { .pin { opacity: .55; } }
  .val { display: flex; align-items: baseline; gap: 6px; min-width: 0; white-space: nowrap; }
  .num { font-size: 24px; font-weight: 600; letter-spacing: -0.02em; color: var(--text-faint); font-variant-numeric: tabular-nums; }
  .unit { color: var(--text-muted); font-size: 13px; }
  .delta { margin-left: auto; font-size: 10.5px; color: var(--text-faint); overflow: hidden; text-overflow: ellipsis; }
  .sp { margin: 2px -14px 0; pointer-events: none; }
  /* narrow cards (phones, quarter-width cells): no room for the daily change */
  .card { container-type: inline-size; }
  @container (max-width: 210px) { .delta { display: none; } }
</style>
