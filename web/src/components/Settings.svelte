<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { app, loadConfig, toast } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n.js';

  let c = $state(JSON.parse(JSON.stringify(app.config)));
  let subnets = $state((c.discovery.subnets || []).join(', '));
  let mqTopics = $state((c.mqtt.topics || []).join(', '));
  let showToken = $state(false);
  let persistence = $state(null);
  let nr = $state(null);
  let saving = $state(false);
  // password for other devices: typed here, stored on the PC only as a hash
  let newPassword = $state('');
  let hasPassword = $state(!!app.hasPassword);
  let hostsText = $state((c.access?.hosts || []).join(', '));
  const MASK = '••••••••';

  // listening on 0.0.0.0 lets phones in the same network open SmartHub
  const port = () => (c.listen.match(/:(\d+)$/) || [, '8787'])[1];
  let phone = $state(/^(0\.0\.0\.0|\[::\]|):/.test(c.listen));
  function setPhone(v) {
    phone = v;
    c.listen = (v ? '0.0.0.0:' : '127.0.0.1:') + port();
  }
  // inside the Android app SmartHub runs on the phone itself: no PC options there
  const inApp = typeof window !== 'undefined' && !!window.SmartHubApp;

  // the same smarthub.config.json works on the PC and on the phone
  async function exportConfig() {
    let full;
    try { full = await api.get('/api/config/export'); } catch (e) { toast(e.message, 'error'); return; }
    const text = JSON.stringify(full, null, 2);
    if (inApp && window.SmartHubApp.saveFile) { // a WebView cannot download blobs: the app saves the file
      const where = window.SmartHubApp.saveFile('smarthub.config.json', text);
      if (where) toast(t('Сохранено: ') + where, 'ok', 5000);
      else toast(t('Не удалось сохранить файл'), 'error');
      return;
    }
    const blob = new Blob([text], { type: 'application/json' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'smarthub.config.json';
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 5000);
  }

  let fileInput = $state();
  async function importConfig(e) {
    const f = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (!f) return;
    let v;
    try { v = JSON.parse(await f.text()); } catch { toast(t('Это не файл настроек SmartHub'), 'error'); return; }
    if (!v || typeof v !== 'object' || !v.openhab || !v.mqtt) { toast(t('Это не файл настроек SmartHub'), 'error'); return; }
    // this device keeps its own address and window mode
    const next = { ...JSON.parse(JSON.stringify(c)), ...v, listen: c.listen, openInBrowser: c.openInBrowser };
    try {
      await api.put('/api/config', next);
      await loadConfig();
      c = JSON.parse(JSON.stringify(app.config));
      subnets = (c.discovery.subnets || []).join(', ');
      mqTopics = (c.mqtt.topics || []).join(', ');
      hostsText = (c.access?.hosts || []).join(', ');
      phone = /^(0\.0\.0\.0|\[::\]|):/.test(c.listen);
      toast(t('Настройки загружены из ') + f.name, 'ok');
      check();
    } catch (err) { toast(err.message, 'error'); }
  }

  async function save() {
    saving = true;
    c.discovery.subnets = subnets.split(/[,\s]+/).map((s) => s.trim().replace(/\.$/, '')).filter(Boolean);
    c.mqtt.topics = mqTopics.split(/[,\s]+/).map((s) => s.trim()).filter(Boolean);
    c.mqtt.port = +c.mqtt.port; c.discovery.from = +c.discovery.from; c.discovery.to = +c.discovery.to; c.discovery.port = +c.discovery.port;
    c.access = { ...(c.access || {}), hosts: hostsText.split(/[,\s]+/).map((s) => s.trim()).filter(Boolean) };
    if (newPassword) {
      if (newPassword.length < 6) { toast(t('Пароль должен быть не короче 6 символов'), 'error'); saving = false; return; }
      c.access.password = newPassword;
    }
    c.services = c.services.filter((s) => s.name && s.url).map((s) => ({ ...s, id: s.id || s.name.toLowerCase().replace(/[^a-z0-9]+/g, '') || 'svc' + Math.random().toString(36).slice(2, 6) }));
    try {
      await api.put('/api/config', c);
      await loadConfig();
      if (newPassword) { newPassword = ''; toast(t('Пароль сохранён: другие устройства войдут заново'), 'ok', 5000); }
      hasPassword = !!app.hasPassword;
      c = JSON.parse(JSON.stringify(app.config));
      toast(t('Настройки сохранены'), 'ok');
      check();
    } catch (e) { toast(e.message, 'error'); }
    saving = false;
  }

  async function check() {
    persistence = null; nr = null;
    try { persistence = await api.get('/api/oh/persistence'); } catch (e) { persistence = { error: e.message }; }
    try { nr = await api.get('/api/nodered/flows'); } catch (e) { nr = { error: e.message }; }
  }

  onMount(check);
</script>

<div class="wrap">
  <div class="page-head">
    <div><h1>{t('Настройки')}</h1><div class="sub">{t('Хранятся в smarthub.config.json')}{inApp ? t(' в приложении') : t(' рядом с программой')} {t('· версия')} {app.version}</div></div>
    <div class="grow"></div>
    <button class="btn" onclick={() => fileInput.click()} title={t('Загрузить smarthub.config.json, например с компьютера')}><Icon name="plus" /> {t('Импорт из файла')}</button>
    <button class="btn" onclick={exportConfig} title={t('Сохранить настройки в файл, чтобы перенести на другое устройство')}><Icon name="external" /> {t('Экспорт настроек')}</button>
    <input type="file" accept=".json,application/json" hidden bind:this={fileInput} onchange={importConfig} />
    <button class="btn primary" onclick={save} disabled={saving}><Icon name="check" /> {t('Сохранить')}</button>
  </div>

  <div class="scroll">
    <div class="grid">
      <section class="panel sec">
        <div class="sh"><Icon name="home" /> openHAB <span class="dot {app.openhab ? 'ok' : 'err'}"></span></div>
        <div><span class="label">{t('Адрес')}</span><input class="input mono" bind:value={c.openhab.url} /></div>
        <div><span class="label">{t('API-токен')}</span>
          <div class="row"><input class="input mono" type={showToken && c.openhab.token !== MASK ? 'text' : 'password'} bind:value={c.openhab.token}
            title={c.openhab.token === MASK ? t('Токен сохранён и не показывается. Сотрите и вставьте новый, чтобы заменить.') : ''} />
            <button class="btn icon" onclick={() => (showToken = !showToken)}><Icon name={showToken ? 'eyeOff' : 'eye'} /></button></div>
        </div>
        <div class="g2">
          <div><span class="label">{t('Страница для графиков')}</span><input class="input mono" bind:value={c.openhab.page} /></div>
          <div><span class="label">{t('ID MQTT-брокера (Bridge)')}</span><input class="input mono" placeholder={t('найти автоматически')} bind:value={c.openhab.bridgeId} /></div>
        </div>
        <div class="info">
          {#if !persistence}<span class="faint">{t('Проверяю persistence…')}</span>
          {:else if persistence.error}<span class="bad">{t('Нет ответа:')} {persistence.error}</span>
          {:else}Persistence: {#each persistence as p}<span class="badge gray">{p.label || p.id}</span> {/each}
            {#if !persistence.length}<span class="bad">{t('не установлена: графики будут пустыми')}</span>{/if}
          {/if}
        </div>
      </section>

      <section class="panel sec">
        <div class="sh"><Icon name="flow" /> Node-RED</div>
        <div><span class="label">{t('Адрес')}</span><input class="input mono" bind:value={c.nodered.url} /></div>
        <div class="g2">
          <div><span class="label">{t('Поток по умолчанию')}</span>
            <select class="input" bind:value={c.nodered.flowId}>
              <option value="">{t('не выбран')}</option>
              {#if c.nodered.flowId && !nr?.flows?.some((f) => f.id === c.nodered.flowId)}<option value={c.nodered.flowId}>{c.nodered.flowId}</option>{/if}
              {#each nr?.flows || [] as f}<option value={f.id}>{f.label} ({f.id})</option>{/each}
            </select>
          </div>
          <div><span class="label">{t('MQTT-брокер в Node-RED')}</span>
            <select class="input" bind:value={c.nodered.brokerId}>
              <option value="">{t('Найти автоматически')}</option>
              {#if c.nodered.brokerId && !nr?.brokers?.some((b) => b.id === c.nodered.brokerId)}<option value={c.nodered.brokerId}>{c.nodered.brokerId}</option>{/if}
              {#each nr?.brokers || [] as b}<option value={b.id}>{b.name || b.broker} ({b.id})</option>{/each}
            </select>
          </div>
        </div>
        {#if nr?.error}<div class="info bad">{t('Нет ответа:')} {nr.error}</div>{:else if nr}<div class="info">{t('Потоков:')} {nr.flows?.length || 0}{t(', брокеров:')} {nr.brokers?.length || 0}</div>{/if}
      </section>

      <section class="panel sec">
        <div class="sh"><Icon name="tree" /> MQTT <span class="dot {app.mqtt ? 'ok' : 'err'}"></span></div>
        <div class="g2">
          <div><span class="label">{t('Брокер')}</span><input class="input mono" bind:value={c.mqtt.host} /></div>
          <div><span class="label">{t('Порт')}</span><input class="input mono" type="number" bind:value={c.mqtt.port} /></div>
          <div><span class="label">{t('Логин')}</span><input class="input" bind:value={c.mqtt.user} /></div>
          <div><span class="label">{t('Пароль')}</span><input class="input" type="password" bind:value={c.mqtt.password}
            title={c.mqtt.password === MASK ? t('Пароль сохранён и не показывается. Сотрите и введите новый, чтобы заменить.') : ''} /></div>
        </div>
        <div><span class="label">{t('Подписаться только на (через запятую, пусто = на все топики)')}</span>
          <input class="input mono" placeholder="tele/#, stat/#, esphome/#" bind:value={mqTopics} /></div>
        <div class="faint small">{t('На загруженном брокере это экономит память и трафик. Мастер видит JSON устройства, только если его топик входит в подписку.')}</div>
      </section>

      <section class="panel sec">
        <div class="sh"><Icon name="radar" /> {t('Автообнаружение')}</div>
        <div><span class="label">{t('Подсети (через запятую)')}</span><input class="input mono" bind:value={subnets} /></div>
        <div class="g3">
          <div><span class="label">{t('С адреса')}</span><input class="input mono" type="number" bind:value={c.discovery.from} /></div>
          <div><span class="label">{t('По адрес')}</span><input class="input mono" type="number" bind:value={c.discovery.to} /></div>
          <div><span class="label">{t('Порт')}</span><input class="input mono" type="number" bind:value={c.discovery.port} /></div>
        </div>
        <div><span class="label">{t('Шаблон топика с JSON (')}{'{id}'} = 1_34)</span><input class="input mono" bind:value={c.discovery.topicTpl} /></div>
      </section>

      <section class="panel sec wide">
        <div class="sh"><Icon name="globe" /> {t('Вкладки сервисов')}
          <div class="grow"></div>
          <button class="btn sm" onclick={() => c.services.push({ id: '', name: '', url: 'http://', icon: 'globe' })}><Icon name="plus" size={14} /> {t('Добавить')}</button>
        </div>
        {#each c.services as s, i}
          <div class="svc">
            <select class="input" style="width:110px" bind:value={s.icon}>
              <option value="home">{t('дом')}</option><option value="flow">{t('поток')}</option><option value="globe">{t('сайт')}</option>
              <option value="chart">{t('график')}</option><option value="cpu">{t('устройство')}</option><option value="zap">{t('энергия')}</option>
            </select>
            <input class="input" style="width:200px" placeholder={t('Название (напр. Home Assistant)')} bind:value={s.name} />
            <input class="input mono" placeholder="http://192.168.1.10:8123" bind:value={s.url} />
            <button class="btn icon danger" onclick={() => c.services.splice(i, 1)}><Icon name="trash" /></button>
          </div>
        {/each}
        {#if !inApp}
        <label class="check"><input type="checkbox" checked={phone} onchange={(e) => setPhone(e.currentTarget.checked)} /> {t('Доступ с телефона: открыть SmartHub для устройств в локальной сети (вступит в силу после перезапуска)')}</label>
        {#if phone}
          <div class="info">
            {#if app.lan.length}{t('В браузере телефона откройте:')} {#each app.lan as a}<span class="badge mono">{a}</span>{/each}
            {:else}{t('Адрес появится здесь после перезапуска SmartHub.')}{/if}
          </div>
          <div class="g2">
            <div><span class="label">{t('Пароль для входа с других устройств')} {#if hasPassword}<span class="badge ok">{t('задан')}</span>{:else}<span class="badge err">{t('не задан')}</span>{/if}</span>
              <input class="input" type="password" autocomplete="new-password" placeholder={hasPassword ? t('новый пароль, чтобы сменить') : t('не короче 6 символов')} bind:value={newPassword} />
            </div>
            <div><span class="label">{t('Дополнительные имена компьютера (необязательно)')}</span>
              <input class="input mono" placeholder="smarthub.home" bind:value={hostsText} />
            </div>
          </div>
          {#if !hasPassword}<div class="info bad">{t('Пока пароль не задан, вход с других устройств закрыт. Этот компьютер пароль не спрашивает.')}</div>{/if}
          {#if hasPassword}<button class="btn sm danger" style="align-self:flex-start" onclick={async () => {
              try { await api.put('/api/config', { ...c, access: { ...(c.access || {}), clearPassword: true } }); await loadConfig(); hasPassword = false; toast(t('Пароль удалён, вход с других устройств закрыт'), 'ok'); }
              catch (e) { toast(e.message, 'error'); } }}><Icon name="trash" size={14} /> {t('Удалить пароль')}</button>{/if}
        {/if}
        <label class="check"><input type="checkbox" bind:checked={c.openInBrowser} /> {t('Открывать SmartHub в браузере, а не в своём окне (вступит в силу после перезапуска)')}</label>
        {/if}
        <div class="faint small">{t('Каждый сервис открывается вкладкой внутри SmartHub через локальный прокси, так что работают логины и вебсокеты. Home Assistant можно добавить сюда позже.')}</div>
      </section>
    </div>
  </div>
</div>

<style>
  .wrap { display: flex; flex-direction: column; height: 100%; }
  .scroll { flex: 1; overflow: auto; padding: 4px 26px 26px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(440px, 100%), 1fr)); gap: 14px; align-items: start; }
  .wide { grid-column: 1 / -1; }
  .sec { padding: 16px; display: flex; flex-direction: column; gap: 12px; }
  .sh { display: flex; align-items: center; gap: 9px; font-weight: 650; font-size: 14px; }
  .g2 { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .g3 { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 12px; }
  .row { display: flex; gap: 8px; }
  .info { font-size: 12px; color: var(--text-muted); display: flex; gap: 6px; flex-wrap: wrap; align-items: center; }
  .bad { color: var(--danger-text); }
  .svc { display: flex; gap: 8px; }
  .small { font-size: 12px; }
  @media (max-width: 760px) {
    .scroll { padding: 4px 10px 16px; }
    .g2, .g3 { grid-template-columns: minmax(0, 1fr); }
    /* service row: icon and name on top, address and delete below */
    .svc { display: grid; grid-template-columns: 110px minmax(0, 1fr) auto; gap: 8px; padding-bottom: 10px; border-bottom: 1px solid var(--line); }
    .svc > :global(*) { width: 100% !important; min-width: 0; }
    .svc > :nth-child(2) { grid-column: 2 / 4; }
    .svc > :nth-child(3) { grid-column: 1 / 3; }
    .svc > :nth-child(4) { width: 38px !important; }
  }
</style>
