<script>
  import { api } from '../lib/api.js';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n.js';

  let { hasPassword = true, onok } = $props();
  let pw = $state('');
  let err = $state('');
  let busy = $state(false);

  async function submit(e) {
    e.preventDefault();
    if (!pw) return;
    busy = true; err = '';
    try {
      await api.post('/api/login', { password: pw });
      onok();
    } catch (x) {
      err = x.message;
      pw = '';
    }
    busy = false;
  }
</script>

<div class="back">
  <form class="card panel" onsubmit={submit}>
    <div class="logo"><Icon name="zap" size={22} stroke={2.2} /></div>
    <h1>SmartHub</h1>
    {#if hasPassword}
      <p class="sub">{t('Это устройство не тот компьютер, на котором запущен SmartHub. Введите пароль из настроек.')}</p>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" type="password" placeholder={t('Пароль')} autocomplete="current-password" bind:value={pw} autofocus />
      {#if err}<div class="err"><Icon name="warning" size={14} /> {err}</div>{/if}
      <button class="btn primary" disabled={busy || !pw}>{#if busy}<Icon name="sync" class="spin" />{/if} {t('Войти')}</button>
    {:else}
      <p class="sub">{t('Вход с других устройств закрыт, потому что пароль не задан.')}</p>
      <p class="sub">{t('На компьютере с SmartHub откройте')} <b>{t('Настройки → Доступ с телефона')}</b> {t('и задайте пароль.')}</p>
      <button type="button" class="btn" onclick={() => location.reload()}><Icon name="reload" /> {t('Проверить ещё раз')}</button>
    {/if}
  </form>
</div>

<style>
  .back { position: fixed; inset: 0; display: grid; place-items: center; padding: 20px; z-index: 200;
    background:
      radial-gradient(700px 420px at 100% -10%, rgb(123 76 245 / 0.22), transparent 60%),
      radial-gradient(600px 400px at -10% 110%, rgb(76 195 232 / 0.08), transparent 60%),
      var(--bg); }
  .card { width: min(380px, 100%); padding: 28px 24px 24px; display: flex; flex-direction: column; gap: 12px; align-items: stretch; text-align: center; box-shadow: var(--shadow-pop); animation: fade-in var(--dur-med) var(--ease-out); }
  .logo { width: 52px; height: 52px; margin: 0 auto 2px; border-radius: 15px; display: grid; place-items: center; color: #fff;
    background: linear-gradient(135deg, var(--accent), #b04cf5); box-shadow: 0 10px 28px -8px var(--accent); }
  h1 { margin: 0; font-size: 20px; }
  .sub { margin: 0; color: var(--text-muted); font-size: 13px; }
  .input { height: 42px; font-size: 15px; text-align: center; }
  .btn { height: 42px; }
  .err { display: flex; gap: 6px; align-items: center; justify-content: center; color: var(--danger-text); font-size: 12.5px; }
</style>
