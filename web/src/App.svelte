<script>
  import { onMount } from 'svelte';
  import { app, loadConfig, connectEvents } from './lib/store.svelte.js';
  import Icon from './components/Icon.svelte';
  import Dashboard from './components/Dashboard.svelte';
  import Explorer from './components/Explorer.svelte';
  import Discovery from './components/Discovery.svelte';
  import Wizard from './components/Wizard.svelte';
  import Settings from './components/Settings.svelte';
  import Toasts from './components/Toasts.svelte';
  import Login from './components/Login.svelte';
  import { api } from './lib/api.js';
  import { view } from './lib/view.svelte.js';
  import { theme, nextTheme } from './lib/theme.svelte.js';
  import { t, lang, setLang } from './lib/i18n.js';
  const themeName = { dark: t('Тёмная'), light: t('Светлая'), auto: t('Как в системе') };

  let navMin = $state(localStorage.getItem('sh.nav') === 'min');
  // on a phone the side panel stays narrow, the screen is for the content
  const collapsed = $derived(view.mobile || navMin);

  // page zoom (Ctrl + wheel): always shown at the bottom of the panel,
  // and for a moment in the middle of the screen right after it changes
  let zoomFlash = $state(false);
  let flashTimer;
  let lastZoom = view.zoom;
  $effect(() => {
    const z = view.zoom;
    if (z === lastZoom) return;
    lastZoom = z;
    zoomFlash = true;
    clearTimeout(flashTimer);
    flashTimer = setTimeout(() => (zoomFlash = false), 1400);
  });
  let opened = $state({}); // services whose iframe was opened once (kept alive)
  let ready = $state(false);
  let error = $state('');

  const main = [
    { id: 'dashboard', label: t('Дашборд'), icon: 'dashboard' },
    { id: 'explorer', label: 'MQTT Explorer', icon: 'tree' },
    { id: 'discovery', label: t('Автообнаружение'), icon: 'radar' },
    { id: 'wizard', label: t('Автодобавление'), icon: 'plusBox' },
  ];

  const services = $derived((app.config?.services || []).filter((s) => s.url));

  // a view that exists: a main screen, settings or a configured service tab
  function known(id) {
    if (id === 'settings' || main.some((m) => m.id === id)) return true;
    return id.startsWith('svc:') && services.some((s) => 'svc:' + s.id === id);
  }

  function go(id) {
    if (!known(id)) id = 'dashboard';
    app.view = id;
    if (id.startsWith('svc:')) opened[id] = true;
    if (decodeURIComponent(location.hash.slice(1)) !== id) location.hash = id;
  }

  // other parts of the app switch views by setting app.view: keep the address in step,
  // so Back/Forward and a page reload land on the same screen
  $effect(() => {
    const v = app.view;
    if (ready && decodeURIComponent(location.hash.slice(1)) !== v) history.replaceState(null, '', '#' + v);
  });

  const DEMO = !!import.meta.env.VITE_DEMO;

  function svcUrl(s) {
    if (DEMO) return 'data:text/html;charset=utf-8,' + encodeURIComponent(
      `<body style="margin:0;height:100vh;display:grid;place-items:center;background:#0f0c16;color:#b9b2c8;font:15px system-ui;text-align:center">` +
      `<div><div style="font-size:20px;color:#efeaf8;margin-bottom:8px">${s.name}</div>${t('В программе здесь открывается настоящий интерфейс {0}<br>({1}) внутри окна SmartHub.', s.name, s.url)}</div></body>`);
    const port = app.proxies?.[s.id];
    return port ? `http://${location.hostname}:${port}/` : s.url;
  }

  function toggleNav() {
    navMin = !navMin;
    localStorage.setItem('sh.nav', navMin ? 'min' : 'full');
  }

  // another device in the network: ask for the password first
  let login = $state(null); // null = not needed, else { hasPassword }
  async function needLogin() {
    if (DEMO) return false;
    try {
      const w = await api.get('/api/whoami');
      if (w.ok) { login = null; return false; }
      login = { hasPassword: w.hasPassword };
      return true;
    } catch { return false; }
  }

  let events = false;
  async function start() {
    error = '';
    try {
      if (await needLogin()) return;
      await loadConfig();
      if (!events) { connectEvents(); events = true; }
      const h = decodeURIComponent(location.hash.slice(1));
      if (h) go(h);
      ready = true;
    } catch (e) {
      error = e.message;
    }
  }

  onMount(() => {
    start();
    window.addEventListener('hashchange', () => ready && go(decodeURIComponent(location.hash.slice(1))));
    // Alt + 1…4 switch the main screens, Alt + 0 opens the settings
    window.addEventListener('keydown', (e) => {
      if (!ready || !e.altKey || e.ctrlKey || e.metaKey) return;
      const n = parseInt(e.key, 10);
      if (n >= 1 && n <= main.length) { e.preventDefault(); go(main[n - 1].id); }
      else if (n === 0) { e.preventDefault(); go('settings'); }
    });
    // the session ran out or the password was changed on the PC
    window.addEventListener('smarthub-login', () => needLogin());
  });
</script>

<div class="shell" class:collapsed>
  <aside class="nav">
    <div class="brand">
      <div class="logo"><Icon name="zap" size={16} stroke={2.2} /></div>
      {#if !collapsed}<span>SmartHub</span>{#if DEMO}<span class="demo" title={t('Демо с примерными данными: ничего не сохраняется и никуда не отправляется')}>demo</span>{/if}{/if}
      {#if !view.mobile}<button class="btn ghost sm icon collapse" title={t('Свернуть панель')} onclick={toggleNav}>
        <Icon name={collapsed ? 'chevronRight' : 'chevronDown'} size={14} />
      </button>{/if}
    </div>

    <nav>
      {#each main as m, i}
        <button class="item" class:active={app.view === m.id} onclick={() => go(m.id)} title="{m.label} (Alt+{i + 1})">
          <Icon name={m.icon} size={18} />
          {#if !collapsed}<span>{m.label}</span>{/if}
        </button>
      {/each}

      {#if services.length}
        <div class="sect">{collapsed ? '' : t('Сервисы')}</div>
        {#each services as s}
          <button class="item" class:active={app.view === 'svc:' + s.id} onclick={() => go('svc:' + s.id)} title={s.name}>
            <Icon name={s.icon || 'globe'} size={18} />
            {#if !collapsed}<span>{s.name}</span>{/if}
            {#if opened['svc:' + s.id] && !collapsed}<span class="live"></span>{/if}
          </button>
        {/each}
      {/if}
    </nav>

    <div class="bottom">
      <div class="status" title={t('Состояние подключений')}>
        <span class="dot {app.mqtt ? 'ok' : 'err'}"></span>
        {#if !collapsed}<span>MQTT</span><span class="faint mono">{app.rate}{t('/с')}</span>{/if}
      </div>
      <div class="status">
        <span class="dot {app.openhab ? 'ok' : 'err'}"></span>
        {#if !collapsed}<span>openHAB</span>{/if}
      </div>
      {#if !view.touch}
        <div class="status zoom" class:changed={view.zoom !== 100} title={t('Масштаб страницы. Ctrl + колёсико или Ctrl +/− меняют его, Ctrl + 0 возвращает 100%')}>
          <Icon name="search" size={12} />
          {#if collapsed}<span class="mono">{view.zoom}</span>{:else}<span>{t('Масштаб')}</span><span class="mono">{view.zoom}%</span>{/if}
        </div>
      {/if}
      <button class="item" onclick={nextTheme} title={t('Тема: {0}. Нажмите, чтобы сменить', themeName[theme.mode])}>
        <Icon name={theme.mode === 'auto' ? 'contrast' : theme.dark ? 'moon' : 'sun'} size={18} />
        {#if !collapsed}<span>{t('Тема:')} {themeName[theme.mode].toLowerCase()}</span>{/if}
      </button>
      <button class="item" onclick={() => setLang(lang === 'ru' ? 'en' : 'ru')} title={lang === 'ru' ? 'Switch to English' : 'Переключить на русский'}>
        <Icon name="globe" size={18} />
        {#if !collapsed}<span>{lang === 'ru' ? 'English' : 'Русский'}</span>{/if}
      </button>
      <button class="item" class:active={app.view === 'settings'} onclick={() => go('settings')} title={t('Настройки (Alt+0)')}>
        <Icon name="settings" size={18} />
        {#if !collapsed}<span>{t('Настройки')}</span>{/if}
      </button>
    </div>
  </aside>

  <main>
    {#if ready && !app.backend && !DEMO}
      <div class="offline" role="status">
        <Icon name="offline" size={15} />
        <span>{t('Нет связи с программой SmartHub. Переподключаюсь…')}</span>
      </div>
    {/if}
    {#if error}
      <div class="empty">
        <Icon name="warning" size={28} />
        <div>{t('Не удалось запустить:')} {error}</div>
        <button class="btn" onclick={() => location.reload()}><Icon name="reload" /> {t('Повторить')}</button>
      </div>
    {:else if ready}
      {#if app.view === 'dashboard'}<Dashboard />
      {:else if app.view === 'explorer'}<Explorer />
      {:else if app.view === 'discovery'}<Discovery />
      {:else if app.view === 'wizard'}<Wizard />
      {:else if app.view === 'settings'}<Settings />
      {/if}

      {#each services as s (s.id + '|' + s.url)}
        {#if opened['svc:' + s.id]}
          <iframe class="svc" class:show={app.view === 'svc:' + s.id} src={svcUrl(s)} title={s.name}></iframe>
        {/if}
      {/each}
    {/if}
  </main>
</div>
<Toasts />
{#if login}
  <Login hasPassword={login.hasPassword} onok={() => { login = null; start(); }} />
{/if}
{#if zoomFlash}
  <div class="zoomflash mono">{view.zoom}%</div>
{/if}

<style>
  .shell {
    display: grid;
    grid-template-columns: 220px 1fr;
    height: 100%;
    background:
      radial-gradient(1200px 600px at 100% -10%, var(--glow-1), transparent 60%),
      radial-gradient(900px 500px at -10% 110%, var(--glow-2), transparent 60%),
      var(--bg);
    transition: grid-template-columns var(--dur-med) var(--ease-out);
  }
  .shell.collapsed { grid-template-columns: 62px 1fr; }

  .nav {
    display: flex; flex-direction: column;
    border-right: 1px solid var(--line);
    background: color-mix(in srgb, var(--bg-sunken) 80%, transparent);
    padding: 12px 10px;
    min-width: 0;
  }
  .demo { font-size: 10px; font-weight: 600; padding: 2px 6px; border-radius: 6px; background: var(--accent-soft); color: var(--accent-text); letter-spacing: .04em; }
  .brand { display: flex; align-items: center; gap: 10px; padding: 4px 6px 16px; font-weight: 700; font-size: 15px; }
  .logo { width: 28px; height: 28px; border-radius: 8px; display: grid; place-items: center; flex: none;
    background: linear-gradient(135deg, var(--accent), #b04cf5); color: #fff; box-shadow: 0 6px 18px -6px var(--accent); }
  .collapse { margin-left: auto; color: var(--text-faint); transform: rotate(90deg); }
  .collapsed .collapse { transform: none; margin: 0; position: absolute; left: 44px; top: 18px; width: 20px; }
  .collapsed .brand { justify-content: center; position: relative; }

  nav { display: flex; flex-direction: column; gap: 2px; flex: 1; overflow: auto; }
  .item {
    display: flex; align-items: center; gap: 11px; width: 100%;
    height: 38px; padding: 0 11px;
    border: 0; border-radius: var(--radius-md);
    background: transparent; color: var(--text-muted);
    text-align: left; font-size: 13.5px;
    transition: background var(--dur-fast), color var(--dur-fast);
  }
  .item span:not(.live) { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .item:hover { background: var(--surface-hover); color: var(--text); }
  .item.active { background: var(--selected); color: var(--text); box-shadow: inset 2px 0 0 var(--accent); }
  .item.active :global(svg) { color: var(--accent-text); }
  .collapsed .item { justify-content: center; padding: 0; }
  .live { width: 6px; height: 6px; border-radius: 50%; background: var(--accent-text); margin-left: auto; opacity: .7; }
  .sect { margin: 16px 11px 6px; font-size: 11px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; color: var(--text-faint); min-height: 1px; }
  .collapsed .sect { border-top: 1px solid var(--line); margin: 10px 6px; }

  .bottom { display: flex; flex-direction: column; gap: 2px; border-top: 1px solid var(--line); padding-top: 10px; }
  .status { display: flex; align-items: center; gap: 9px; padding: 4px 13px; font-size: 12px; color: var(--text-muted); }
  .status .mono { margin-left: auto; font-size: 11px; }
  .collapsed .status { justify-content: center; padding: 6px 0; }

  .zoom :global(svg) { color: var(--text-faint); }
  .zoom.changed .mono { color: var(--accent-text); }
  .collapsed .zoom .mono { font-size: 10px; margin: 0; }
  .zoomflash {
    position: fixed; left: 50%; top: 50%; z-index: 120; pointer-events: none;
    transform: translate(-50%, -50%);
    padding: 12px 22px; border-radius: 16px; font-size: 26px; font-weight: 600;
    background: color-mix(in srgb, var(--surface-2) 90%, transparent); color: var(--text);
    border: 1px solid var(--line-focus); box-shadow: var(--shadow-pop); backdrop-filter: blur(8px);
    animation: fade-in var(--dur-med) var(--ease-out);
  }
  @media (max-width: 760px) {
    .shell, .shell.collapsed { grid-template-columns: 54px 1fr; }
    .nav { padding: 10px 6px; }
  }
  main { position: relative; min-width: 0; overflow: hidden; }
  .offline {
    position: absolute; top: 10px; left: 50%; transform: translateX(-50%); z-index: 60;
    display: flex; align-items: center; gap: 9px; padding: 8px 14px; border-radius: 999px;
    background: color-mix(in srgb, var(--danger-soft) 92%, transparent); color: var(--danger-text);
    border: 1px solid color-mix(in srgb, var(--danger) 45%, transparent); box-shadow: var(--shadow-pop);
    font-size: 12.5px; backdrop-filter: blur(8px); animation: fade-in var(--dur-med) var(--ease-out);
  }
  .svc { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; background: #fff; visibility: hidden; }
  .svc.show { visibility: visible; z-index: 2; }
</style>
