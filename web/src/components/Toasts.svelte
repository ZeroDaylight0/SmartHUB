<script>
  import { app, dismiss } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n.js';
</script>

<div class="toasts">
  {#each app.toasts as n (n.id)}
    <div class="toast {n.kind}" role={n.kind === 'error' ? 'alert' : 'status'}>
      <Icon name={n.kind === "error" ? "warning" : n.kind === "ok" ? "check" : "info"} size={15} />
      <span class="tx">{n.text}</span>
      <button class="x" title={t('Закрыть')} onclick={() => dismiss(n.id)}><Icon name="close" size={13} /></button>
    </div>
  {/each}
</div>

<style>
  .toasts { position: fixed; right: 18px; bottom: 18px; display: flex; flex-direction: column; gap: 8px; z-index: 100; }
  .toast {
    display: flex; align-items: center; gap: 10px; max-width: 420px;
    padding: 10px 8px 10px 14px; border-radius: var(--radius-md);
    background: var(--surface-2); border: 1px solid var(--line-strong); box-shadow: var(--shadow-pop);
    animation: fade-in var(--dur-med) var(--ease-out);
  }
  @media (max-width: 760px) { .toasts { left: 10px; right: 10px; bottom: 10px; } .toast { max-width: none; } }
  .tx { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .x { flex: none; width: 24px; height: 24px; display: grid; place-items: center; border: 0; border-radius: 6px; background: transparent; color: var(--text-faint); }
  .x:hover { background: var(--surface-hover); color: var(--text); }
  .toast { box-shadow: var(--shadow-pop), inset 3px 0 0 var(--accent); }
  .toast.ok { box-shadow: var(--shadow-pop), inset 3px 0 0 var(--success); }
  .toast.error { box-shadow: var(--shadow-pop), inset 3px 0 0 var(--danger); }
  .toast.ok > :global(svg) { color: var(--success); }
  .toast.error { border-color: color-mix(in srgb, var(--danger) 50%, var(--line-strong)); }
  .toast.error > :global(svg) { color: var(--danger-text); }
  .toast.info > :global(svg) { color: var(--accent-text); }
</style>
