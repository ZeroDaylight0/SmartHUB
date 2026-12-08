<script>
  import { onMount } from 'svelte';
  import { items } from '../lib/store.svelte.js';
  import { fmtValue } from '../lib/api.js';
  import { sparkHistory } from '../lib/history.js';
  import Spark from './Spark.svelte';

  let { card, color, onopen } = $props();
  let el;
  let spark = $state([]);
  let visible = false;

  const it = $derived(items[card.item]);
  const value = $derived(fmtValue(it?.s, it?.p));
  const missing = $derived(!it || it.s === 'NULL' || it.s === 'UNDEF');
  const trend = $derived(card.trend || card.item);

  async function load() {
    spark = await sparkHistory(trend);
  }

  onMount(() => {
    const io = new IntersectionObserver((e) => {
      if (e[0].isIntersecting && !visible) { visible = true; load(); }
      else if (!e[0].isIntersecting) visible = false;
    }, { rootMargin: '200px' });
    io.observe(el);
    const iv = setInterval(() => visible && load(), 300_000);
    return () => { io.disconnect(); clearInterval(iv); };
  });
</script>

<button bind:this={el} class="card" class:missing onclick={() => onopen(card)} title={card.item}>
  <div class="top">
    <span class="title">{card.title || it?.l || card.item}</span>
  </div>
  <div class="val">
    <span class="num mono" style="color:{missing ? '' : 'var(--text)'}">{value}</span>
    {#if card.footer}<span class="unit">{card.footer}</span>{/if}
  </div>
  <div class="sp"><Spark data={spark} {color} height={38} /></div>
</button>

<style>
  .card {
    position: relative; display: flex; flex-direction: column; gap: 2px; width: 100%; min-width: 0;
    padding: 12px 14px 0; text-align: left; overflow: hidden;
    border: 1px solid var(--line); border-radius: var(--radius-md);
    background: var(--surface-2);
    transition: border-color var(--dur-fast), transform var(--dur-fast), background var(--dur-fast);
  }
  .card:hover { border-color: var(--line-focus); background: var(--surface-hover); }
  .card:active { transform: translateY(1px); }
  .top { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .title { color: var(--text-muted); font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .val { display: flex; align-items: baseline; gap: 6px; min-width: 0; white-space: nowrap; }
  .num { font-size: 24px; font-weight: 600; letter-spacing: -0.02em; color: var(--text-faint); font-variant-numeric: tabular-nums; }
  .unit { color: var(--text-muted); font-size: 13px; }
  .sp { margin: 2px -14px 0; }
</style>
