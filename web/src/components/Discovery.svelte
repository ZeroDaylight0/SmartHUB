<script>
  import { onMount } from 'svelte';
  import { api, timeAgo } from '../lib/api.js';
  import { app, onDiscovery, onReconnect, toast } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n.js';

  let devices = $state([]);
  let scanning = $state(false);
  let progress = $state({ done: 0, total: 0 });
  let tab = $state('new');
  let q = $state('');
  let kind = $state('all');
  let manIP = $state('');
  let manName = $state('');
  let liveFound = $state(0);

  async function load() {
    try {
      const r = await api.get('/api/discovery');
      devices = r.devices || [];
      scanning = r.scanning;
    } catch (e) { toast(e.message, 'error'); }
  }

  async function scan() {
    liveFound = 0;
    progress = { done: 0, total: 0 };
    try {
      const r = await api.post('/api/discovery/scan');
      scanning = true; // already running counts too: the progress keeps coming
      if (!r.started) toast(t('Сканирование уже идёт'), 'info');
    } catch (e) { toast(e.message, 'error'); }
  }

  const lists = $derived.by(() => {
    const s = q.trim().toLowerCase();
    const f = devices.filter((d) => (kind === 'all' || d.kind === kind) &&
      (!s || `${d.ip} ${d.name} ${d.title} ${d.topic || ''}`.toLowerCase().includes(s)));
    return {
      new: f.filter((d) => !d.known && !d.hidden),
      current: f.filter((d) => d.known && !d.hidden),
      hidden: f.filter((d) => d.hidden),
    };
  });
  const shown = $derived(lists[tab]);

  function addToWizard(d) {
    app.wizardPrefill = { ip: d.ip, name: cleanName(d.name), topic: d.topic, kind: d.kind, sensors: d.sensors };
    app.view = 'wizard';
  }
  function cleanName(n) { return (n || '').replace(/\s*-\s*(Main Menu|Tasmota|ESPHome).*$/i, '').trim(); }

  async function hide(d, v) {
    try {
      await api.post(v ? '/api/discovery/hide' : '/api/discovery/unhide', { ips: [d.ip] });
      d.hidden = v;
      devices = [...devices];
    } catch (e) { toast(e.message, 'error'); }
  }
  async function remove(d) {
    try {
      await api.post('/api/discovery/manual', { ip: d.ip, remove: true });
      devices = devices.filter((x) => x.ip !== d.ip);
    } catch (e) { toast(e.message, 'error'); }
  }
  const webUrl = (d) => {
    const p = app.config?.discovery?.port;
    return 'http://' + d.ip + (p && p !== 80 ? ':' + p : '');
  };
  async function addManual() {
    if (!/^\d{1,3}(\.\d{1,3}){3}$/.test(manIP.trim())) { toast(t('Введите IP-адрес вида 192.168.1.40'), 'error'); return; }
    try {
      const d = await api.post('/api/discovery/manual', { ip: manIP, name: manName });
      devices = [...devices.filter((x) => x.ip !== d.ip), d];
      manIP = ''; manName = '';
      toast(t('Устройство добавлено'), 'ok');
    } catch (e) { toast(e.message, 'error'); }
  }

  const kinds = { tasmota: 'Tasmota', esphome: 'ESPHome', arduino: 'Arduino', other: t('Другое') };

  onMount(() => {
    load();
    const off = onReconnect(load); // the end of a scan may have been missed
    const offDisc = onDiscovery((m) => {
      if (m.total) progress = { done: m.done, total: m.total };
      if (m.found) liveFound++;
      if (m.finished) { scanning = false; load(); toast(t('Сканирование завершено: найдено {0}', m.count), 'ok'); }
    });
    return () => { off(); offDisc(); };
  });
</script>

<div class="wrap">
  <div class="page-head">
    <div>
      <h1>{t('Автообнаружение')}</h1>
      <div class="sub">{t('Подсети')} {app.config?.discovery?.subnets?.map((s) => `${s}.${app.config.discovery.from}–${app.config.discovery.to}`).join(', ')} {t('· порт')} {app.config?.discovery?.port}</div>
    </div>
    <div class="grow"></div>
    <button class="btn primary" onclick={scan} disabled={scanning}>
      <Icon name={scanning ? 'sync' : 'radar'} class={scanning ? 'spin' : ''} /> {scanning ? t('Сканирую…') : t('Сканировать сеть')}
    </button>
  </div>

  {#if scanning}
    <div class="prog">
      <div class="bar"><div style="width:{progress.total ? (progress.done / progress.total) * 100 : 3}%"></div></div>
      <span class="faint small mono">{progress.done}/{progress.total} {t('· найдено')} {liveFound}</span>
    </div>
  {/if}

  <div class="scroll">
    <div class="bar2">
      <div class="tabs">
        <button class:on={tab === 'new'} onclick={() => (tab = 'new')}>{t('Новые')} <span class="badge">{lists.new.length}</span></button>
        <button class:on={tab === 'current'} onclick={() => (tab = 'current')}>{t('Текущие')} <span class="badge gray">{lists.current.length}</span></button>
        <button class:on={tab === 'hidden'} onclick={() => (tab = 'hidden')}>{t('Скрытые')} <span class="badge gray">{lists.hidden.length}</span></button>
      </div>
      <div class="grow"></div>
      <div class="kinds">
        {#each ['all', 'tasmota', 'esphome', 'arduino', 'other'] as k}
          <button class="chip" class:on={kind === k} onclick={() => (kind = k)}>{k === 'all' ? t('Все') : kinds[k]}</button>
        {/each}
      </div>
      <div class="search dsearch">
        <Icon name="search" size={15} />
        <input class="input" placeholder={t('IP, имя, топик')} bind:value={q} />
      </div>
    </div>

    <div class="panel list">
      {#if !shown.length}
        <div class="empty">
          {#if !devices.length}<Icon name="radar" size={28} /> {t('Нажмите «Сканировать сеть», чтобы найти устройства')}
          {:else if tab === 'new'}{t('Новых устройств нет. Всё найденное уже есть в openHAB или скрыто.')}
          {:else}{t('Пусто')}{/if}
        </div>
      {:else}
        {#each shown as d (d.ip)}
          <div class="dev" class:off={!d.online}>
            <div class="kind {d.kind}">{(kinds[d.kind] || d.kind).slice(0, 1)}</div>
            <div class="info">
              <div class="nm">{cleanName(d.name) || d.ip}
                <span class="badge gray">{kinds[d.kind] || d.kind}</span>
                {#if d.manual}<span class="badge">{t('вручную')}</span>{/if}
                {#if !d.online}<span class="badge err">{t('не в сети')}</span>{/if}
              </div>
              <div class="faint small mono">
                {d.ip}{#if d.topic} · topic {d.topic}{/if}{#if d.version} · v{d.version}{/if}{#if d.thingUid} · {d.thingUid}{/if}
                {#if d.lastSeen} · {timeAgo(d.lastSeen * 1000)}{/if}
              </div>
            </div>
            <div class="acts">
            <a class="btn sm ghost" href={webUrl(d)} target="_blank" rel="noreferrer" title={t('Открыть веб-интерфейс')}><Icon name="external" size={14} /></a>
            {#if tab !== 'hidden'}
              <button class="btn sm" class:primary={!d.known} onclick={() => addToWizard(d)}>
                <Icon name="plus" size={14} /> {d.known ? t('Добавить значения') : t('Добавить')}
              </button>
              <button class="btn sm ghost icon" title={t('Скрыть (не подходит)')} onclick={() => hide(d, true)}><Icon name="eyeOff" size={14} /></button>
            {:else}
              <button class="btn sm" onclick={() => hide(d, false)}><Icon name="eye" size={14} /> {t('Вернуть')}</button>
            {/if}
            <button class="btn sm ghost icon danger" title={t('Удалить из списка')} onclick={() => remove(d)}><Icon name="trash" size={14} /></button>
            </div>
          </div>
        {/each}
      {/if}
    </div>

    <div class="panel manual">
      <Icon name="plus" />
      <span>{t('Добавить вручную')}</span>
      <input class="input mono mip" placeholder="192.168.1.40" bind:value={manIP} />
      <input class="input mname" placeholder={t('Имя (необязательно)')} bind:value={manName} />
      <button class="btn" onclick={addManual} disabled={!manIP}>{t('Добавить')}</button>
    </div>
  </div>
</div>

<style>
  .wrap { display: flex; flex-direction: column; height: 100%; }
  .scroll { flex: 1; overflow: auto; padding: 4px 26px 26px; display: flex; flex-direction: column; gap: 12px; }
  .prog { display: flex; align-items: center; gap: 12px; padding: 0 26px 10px; }
  .bar { flex: 1; height: 6px; border-radius: 999px; background: var(--surface-2); overflow: hidden; }
  .bar div { height: 100%; background: linear-gradient(90deg, var(--accent), #b04cf5); transition: width .3s; }
  .small { font-size: 12px; }
  .bar2 { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .tabs { display: flex; background: var(--bg-sunken); border: 1px solid var(--line-strong); border-radius: 10px; padding: 3px; }
  .tabs button { display: flex; align-items: center; gap: 7px; border: 0; background: transparent; padding: 6px 14px; border-radius: 7px; color: var(--text-muted); }
  .tabs button.on { background: var(--surface-hover); color: var(--text); }
  .list { display: flex; flex-direction: column; }
  .dev { display: flex; align-items: center; gap: 12px; padding: 10px 14px; border-bottom: 1px solid var(--line); }
  .dev:last-child { border-bottom: 0; }
  .dev:hover { background: var(--surface-2); }
  .dev.off { opacity: .6; }
  .kind { width: 34px; height: 34px; border-radius: 9px; display: grid; place-items: center; font-weight: 700; flex: none; background: var(--surface-hover); color: var(--text-muted); }
  .kind.tasmota { background: var(--kind-tasmota-bg); color: var(--kind-tasmota); }
  .kind.esphome { background: var(--kind-esphome-bg); color: var(--kind-esphome); }
  .kind.arduino { background: var(--kind-arduino-bg); color: var(--kind-arduino); }
  .info { flex: 1; min-width: 0; }
  .nm { display: flex; align-items: center; gap: 7px; font-weight: 600; }
  .kinds { display: flex; gap: 6px; }
  .dsearch { width: 240px; }
  .acts { display: flex; align-items: center; gap: 6px; flex: none; }
  .nm { flex-wrap: wrap; }
  .info .mono { overflow-wrap: anywhere; }
  .mip { width: 180px; }
  .mname { width: 220px; }
  @media (max-width: 760px) {
    .scroll { padding: 4px 10px 16px; gap: 10px; }
    .prog { padding: 0 10px 10px; }
    .bar2 { gap: 8px; }
    .bar2 .grow { display: none; }
    .tabs { width: 100%; }
    .tabs button { flex: 1; justify-content: center; padding: 7px 6px; gap: 5px; }
    .kinds { width: 100%; overflow-x: auto; scrollbar-width: none; padding-bottom: 2px; }
    .kinds::-webkit-scrollbar { display: none; }
    .dsearch { width: 100%; }
    .dev { display: grid; grid-template-columns: 34px minmax(0, 1fr); column-gap: 12px; row-gap: 10px; align-items: start; padding: 12px; }
    .acts { grid-column: 1 / -1; flex-wrap: wrap; justify-content: flex-end; border-top: 1px solid var(--line); padding-top: 10px; }
    .acts .btn:not(.icon) { flex: 1; }
    .acts a.btn { flex: none; }
    .manual > :global(svg) { display: none; }
    .manual > span { width: 100%; font-weight: 600; }
    .mip, .mname { width: 100%; }
    .manual .btn { width: 100%; }
  }
  .manual { display: flex; align-items: center; gap: 10px; padding: 12px 14px; flex-wrap: wrap; }
</style>
