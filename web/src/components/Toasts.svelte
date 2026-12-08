<script>
  import { app } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
</script>

<div class="toasts">
  {#each app.toasts as t (t.id)}
    <div class="toast {t.kind}">
      <Icon name={t.kind === 'error' ? 'warning' : t.kind === 'ok' ? 'check' : 'info'} size={15} />
      <span>{t.text}</span>
    </div>
  {/each}
</div>

<style>
  .toasts { position: fixed; right: 18px; bottom: 18px; display: flex; flex-direction: column; gap: 8px; z-index: 100; }
  .toast {
    display: flex; align-items: center; gap: 10px; max-width: 420px;
    padding: 10px 14px; border-radius: var(--radius-md);
    background: var(--surface-2); border: 1px solid var(--line-strong); box-shadow: var(--shadow-pop);
    animation: fade-in var(--dur-med) var(--ease-out);
  }
  @media (max-width: 760px) { .toasts { left: 10px; right: 10px; bottom: 10px; } .toast { max-width: none; } }
  .toast.ok :global(svg) { color: var(--success); }
  .toast.error { border-color: color-mix(in srgb, var(--danger) 50%, var(--line-strong)); }
  .toast.error :global(svg) { color: var(--danger-text); }
  .toast.info :global(svg) { color: var(--accent-text); }
</style>
