<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { app, toast } from '../lib/store.svelte.js';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n.js';

  const MAIN = [
    { key: 'voltage', title: 'Voltage', unit: 'V', re: /(^|\.)voltage$/i },
    { key: 'current', title: 'Current', unit: 'A', re: /(^|\.)current$/i },
    { key: 'power', title: 'Power', unit: 'W', re: /(^|\.)(active)?power$/i },
    { key: 'energy', title: 'Energy', unit: 'kWh', re: /(^|\.)(total|energy)$/i },
    { key: 'apparent_power', title: 'Apparent Power', unit: 'VA', re: /apparentpower$/i },
    { key: 'reactive_power', title: 'Reactive Power', unit: 'var', re: /reactivepower$/i },
    { key: 'frequency', title: 'Frequency', unit: 'Hz', re: /frequency$/i },
    { key: 'power_factor', title: 'Power Factor', unit: '', re: /factor$/i },
    { key: 'temperature', title: 'Temperature', unit: '°C', re: /temperature$/i },
    { key: 'humidity', title: 'Humidity', unit: '%', re: /humidity$/i },
  ];
  const BMS = [
    { key: 'soc', title: 'SOC', unit: '%', re: /(soc|capacity_?remaining|percent)/i },
    { key: 'bms_temperature', title: 'BMS Temperature', unit: '°C', re: /(mos|bms).*temp/i },
    { key: 'cell_delta', title: 'Cell Delta', unit: 'V', re: /(delta|diff)/i },
  ];
  const SOLAR = [
    { key: 'pv_voltage', title: 'PV Voltage', unit: 'V', re: /pv.*volt/i },
    { key: 'pv_current', title: 'PV Current', unit: 'A', re: /pv.*curr/i },
    { key: 'pv_power', title: 'PV Power', unit: 'W', re: /pv.*pow/i },
    { key: 'pv_energy', title: 'PV Energy Today', unit: 'kWh', re: /(pv.*(energy|today)|yield)/i },
  ];

  const empty = () => ({
    name: '', ip: '', deviceId: '', idTouched: false,
    addToPage: true,
    nr: true, flowId: '', newLabel: '', sourceTopic: '', sourceTouched: false,
    sel: { voltage: true, current: true },
    units: {}, topics: {}, paths: {}, titles: {},
    bms: false, cells: 4, cellPath: '', cellTopicTouched: false,
    solar: false,
  });

  let f = $state(JSON.parse(localStorage.getItem('sh.wizard') || 'null') || empty());
  let flows = $state([]);
  let sample = $state(null);
  let sampleFrom = $state('');
  let plan = $state(null);
  let result = $state(null);
  let busy = $state(false);

  $effect(() => { localStorage.setItem('sh.wizard', JSON.stringify(f)); });

  const cfg = $derived(app.config);
  // number of BMS cells, kept within 0..32 whatever is typed into the field
  const cellCount = $derived(Math.min(32, Math.max(0, Math.floor(+f.cells) || 0)));
  const id = $derived(f.idTouched ? f.deviceId : idFromIp(f.ip));
  const nameId = $derived(ident(f.name));

  function idFromIp(ip) {
    const p = (ip || '').trim().split('.');
    return p.length === 4 && p.every((x) => x !== '') ? `${p[2]}_${p[3]}` : '';
  }
  function ident(s) {
    const tr = { а:'a',б:'b',в:'v',г:'g',д:'d',е:'e',ё:'e',ж:'zh',з:'z',и:'i',й:'y',к:'k',л:'l',м:'m',н:'n',о:'o',п:'p',р:'r',с:'s',т:'t',у:'u',ф:'f',х:'h',ц:'c',ч:'ch',ш:'sh',щ:'sch',ъ:'',ы:'y',ь:'',э:'e',ю:'yu',я:'ya' };
    let o = '';
    for (const ch of s || '') {
      const lo = ch.toLowerCase();
      if (lo in tr) { let r = tr[lo]; if (lo !== ch && r) r = r[0].toUpperCase() + r.slice(1); o += r; } else o += ch;
    }
    return o.replace(/[^A-Za-z0-9_]+/g, '_').replace(/_+/g, '_').replace(/^_|_$/g, '');
  }

  const srcTopic = $derived(f.sourceTouched ? f.sourceTopic : (cfg?.discovery?.topicTpl || 'tele/tasmota_{id}/SENSOR').replace('{id}', id || '…'));
  const base = $derived(srcTopic.replace(/\/+$/, ''));
  const defTopic = (key) => `${base}/${key}`;

  // all values the user selected, in display order
  const values = $derived.by(() => {
    const out = [];
    const push = (d, group) => {
      if (!f.sel[d.key]) return;
      out.push({
        key: d.key, group, title: f.titles[d.key] || d.title, unit: f.units[d.key] ?? d.unit,
        topic: f.topics[d.key] || defTopic(d.key), jsonPath: f.nr ? (f.paths[d.key] ?? guess(d.re) ?? '') : '',
      });
    };
    MAIN.forEach((d) => push(d, 'main'));
    if (f.bms) {
      BMS.forEach((d) => push(d, 'bms'));
      for (let i = 1; i <= cellCount; i++) {
        const key = `cell${i}`;
        out.push({
          key, group: 'cells', title: `Voltage_cell${i}`, unit: 'V',
          topic: f.topics[key] || defTopic(key),
          jsonPath: f.nr ? (f.paths[key] ?? cellGuess(i) ?? '') : '',
        });
      }
    }
    if (f.solar) SOLAR.forEach((d) => push(d, 'solar'));
    return out;
  });

  // ---------- device JSON sample ----------
  const fields = $derived.by(() => {
    const out = [];
    const walk = (o, p) => {
      if (o && typeof o === 'object') {
        for (const k of Object.keys(o)) walk(o[k], p ? `${p}.${k}` : k);
      } else if (p) out.push({ path: p, value: o });
    };
    if (sample && typeof sample === 'object') walk(sample, '');
    return out.filter((x) => typeof x.value === 'number' || (typeof x.value === 'string' && x.value !== '' && !isNaN(+x.value)));
  });

  function guess(re) {
    if (!re) return null;
    const hit = fields.find((x) => re.test(x.path));
    return hit ? hit.path : null;
  }
  function cellGuess(i) {
    if (f.cellPath) return f.cellPath.replace('{i}', String(i)).replace('{i0}', String(i - 1));
    const hit = fields.find((x) => new RegExp(`cell(_?0?${i}(_?v(oltage)?)?|_?v(oltage)?_?0?${i})$`, 'i').test(x.path));
    return hit ? hit.path : null;
  }

  // the JSON of one device must not fill in the fields of another
  let sampleTopic = '';
  $effect(() => { if (sample && srcTopic !== sampleTopic) { sample = null; sampleFrom = ''; } });

  async function loadSample() {
    sample = null; sampleFrom = '';
    sampleTopic = srcTopic;
    try {
      const d = await api.get('/api/mqtt/topic?t=' + encodeURIComponent(srcTopic));
      if (!d.missing) {
        try { sample = JSON.parse(d.p); sampleFrom = 'MQTT ' + srcTopic; } catch {}
      }
    } catch {}
    if (sampleTopic !== srcTopic) { sample = null; return; } // edited while loading
    if (!sample && app.wizardPrefill?.sensors && app.wizardPrefill.ip === f.ip.trim()) {
      sample = app.wizardPrefill.sensors;
      sampleFrom = t('веб-интерфейс устройства (Status 8)');
    }
    if (!sample) toast(t('Пока нет JSON в ') + srcTopic + t('. Подождите телеметрию или укажите поля вручную.'), 'info', 5000);
  }

  async function loadFlows() {
    try { flows = (await api.get('/api/nodered/flows')).flows || []; } catch (e) { flows = []; }
  }

  function buildReq() {
    const combined = f.bms && cellCount > 0 && f.sel.voltage
      ? [{ title: `${cellCount}cells_in_1graph`, item: 'voltage', analyzer: Array.from({ length: cellCount }, (_, i) => `cell${i + 1}`) }]
      : [];
    return {
      name: f.name, ip: f.ip.trim(), deviceId: id, values: values.map(({ key, title, unit, topic, jsonPath, group }) => ({ key, title, unit, topic, jsonPath, group })),
      combined, addToPage: f.addToPage,
      nodered: { enabled: f.nr, flowId: f.flowId, newLabel: f.newLabel || f.name, sourceTopic: srcTopic },
    };
  }

  // the preview belongs to the form as it was: any later change hides it,
  // so «Создать» never runs something the user has not seen
  const reqKey = $derived(JSON.stringify(buildReq()));
  let planKey = '';
  $effect(() => { if (plan && reqKey !== planKey) { plan = null; result = null; } });

  async function preview() {
    busy = true; plan = null; result = null;
    const req = buildReq();
    try { planKey = JSON.stringify(req); plan = await api.post('/api/wizard/plan', req); }
    catch (e) { toast(e.message, 'error', 6000); }
    busy = false;
  }

  async function apply() {
    busy = true;
    try {
      if (JSON.stringify(buildReq()) !== planKey) { plan = null; toast(t('Форма изменилась: посмотрите предпросмотр ещё раз'), 'info'); busy = false; return; }
      result = await api.post('/api/wizard/apply', buildReq());
      toast(result.ok ? t('Устройство добавлено') : t('Готово, но с ошибками'), result.ok ? 'ok' : 'error');
    } catch (e) { toast(e.message, 'error', 6000); }
    busy = false;
  }

  function reset() { f = empty(); plan = null; result = null; sample = null; }

  onMount(() => {
    loadFlows();
    const p = app.wizardPrefill;
    if (p && !p.used) {
      f = empty();
      f.ip = p.ip || '';
      f.name = p.name || '';
      if (p.topic) { f.sourceTopic = `tele/${p.topic}/SENSOR`; f.sourceTouched = true; }
      f.nr = p.kind !== 'esphome';
      app.wizardPrefill = { ...p, used: true };
      setTimeout(loadSample, 100);
    }
  });

  const setSel = (k, v) => { f.sel[k] = v; plan = null; };
</script>

{#snippet valueRow(d)}
  <div class="vrow" class:on={f.sel[d.key]}>
    <label class="check"><input type="checkbox" checked={!!f.sel[d.key]} onchange={(e) => setSel(d.key, e.currentTarget.checked)} />
      <span class="vt">{f.titles[d.key] || d.title}</span></label>
    {#if f.sel[d.key]}
      <div class="vfields">
        <div class="fcol unit">
          <span class="mini">{t('ед.')}</span>
          <input class="input sm" value={f.units[d.key] ?? d.unit} oninput={(e) => (f.units[d.key] = e.currentTarget.value)} />
        </div>
        <div class="fcol grow">
          <span class="mini">{t('топик для openHAB')}</span>
          <input class="input sm mono" value={f.topics[d.key] || defTopic(d.key)} oninput={(e) => (f.topics[d.key] = e.currentTarget.value)} />
        </div>
        {#if f.nr}
          <div class="fcol path">
            <span class="mini">{t('поле в JSON')}</span>
            <input class="input sm mono" list="jsonfields" placeholder={t('напр. ENERGY.Voltage')}
              value={f.paths[d.key] ?? guess(d.re) ?? ''} oninput={(e) => (f.paths[d.key] = e.currentTarget.value)} />
          </div>
        {/if}
      </div>
      <div class="iname mono faint">item: {nameId || t('Имя')}_{d.key}_{id || 'IP'}</div>
    {/if}
  </div>
{/snippet}

<datalist id="jsonfields">
  {#each fields as x}<option value={x.path}>{x.value}</option>{/each}
</datalist>

<div class="wrap">
  <div class="page-head">
    <div>
      <h1>{t('Автодобавление')}</h1>
      <div class="sub">{t('Thing, каналы, items, связи и графики на странице «')}{cfg?.openhab?.page}{t('» за один раз')}</div>
    </div>
    <div class="grow"></div>
    <button class="btn" onclick={reset}><Icon name="trash" /> {t('Очистить')}</button>
  </div>

  <div class="scroll">
    <div class="cols">
      <div class="form">
        <section class="panel sec">
          <div class="sh"><span class="num">1</span> {t('Устройство')}</div>
          <div class="g3">
            <div><span class="label">{t('Имя устройства')}</span><input class="input" placeholder="KRAFT20A" bind:value={f.name} /></div>
            <div><span class="label">{t('IP-адрес')}</span><input class="input mono" placeholder="192.168.1.34" bind:value={f.ip} /></div>
            <div><span class="label">{t('ID в openHAB')}</span>
              <input class="input mono" value={id} oninput={(e) => { f.idTouched = true; f.deviceId = e.currentTarget.value; }} />
            </div>
          </div>
          <div class="faint small">Thing: <span class="mono">mqtt:topic:{cfg?.openhab?.bridgeId || t('<брокер>')}:{id || '…'}</span> {t('· блок на странице:')} <b>{f.name || t('Имя')} {f.ip || 'IP'}</b></div>
        </section>

        <section class="panel sec">
          <div class="sh"><span class="num">2</span> {t('Откуда брать данные')}
            <div class="grow"></div>
            <label class="switch" title={t('Разбирать JSON через Node-RED')}><input type="checkbox" bind:checked={f.nr} /></label>
            <span class="small">{f.nr ? t('JSON через Node-RED') : t('готовые топики')}</span>
          </div>
          {#if f.nr}
            <div class="g2">
              <div><span class="label">{t('Топик с JSON от устройства')}</span>
                <input class="input mono" value={srcTopic} oninput={(e) => { f.sourceTouched = true; f.sourceTopic = e.currentTarget.value; }} />
              </div>
              <div><span class="label">{t('Поток Node-RED')}</span>
                <select class="input" bind:value={f.flowId}>
                  {#if cfg?.nodered?.flowId}<option value="">{t('По умолчанию (')}{cfg.nodered.flowId})</option>{:else}<option value="" disabled>{t('Выберите поток')}</option>{/if}
                  {#each flows as fl}<option value={fl.id}>{fl.label} ({fl.id})</option>{/each}
                  <option value="new">{t('+ Создать новый поток')}</option>
                </select>
              </div>
            </div>
            {#if f.flowId === 'new'}
              <div><span class="label">{t('Название нового потока')}</span><input class="input" placeholder={f.name || t('Новый поток')} bind:value={f.newLabel} /></div>
            {/if}
            <div class="sample">
              <button class="btn sm" onclick={loadSample}><Icon name="search" size={14} /> {t('Посмотреть JSON устройства')}</button>
              {#if sample}<span class="faint small">{t('из')} {sampleFrom}{t(': найдено')} {fields.length} {t('числовых полей, подставлены автоматически')}</span>{/if}
            </div>
            {#if sample}
              <div class="fieldlist">
                {#each fields as x}<span class="fl mono"><b>{x.path}</b> {String(x.value)}</span>{/each}
              </div>
            {/if}
          {:else}
            <div class="faint small">{t('Устройство (например, ESPHome) уже публикует каждое значение в свой топик. Node-RED не нужен, укажите топики ниже.')}</div>
            <div><span class="label">{t('Базовый топик (к нему добавится /voltage, /current…)')}</span>
              <input class="input mono" value={srcTopic} oninput={(e) => { f.sourceTouched = true; f.sourceTopic = e.currentTarget.value; }} />
            </div>
          {/if}
        </section>

        <section class="panel sec">
          <div class="sh"><span class="num">3</span> {t('Что снимать')}</div>
          <div class="vals">{#each MAIN as d}{@render valueRow(d)}{/each}</div>
        </section>

        <section class="panel sec" class:dim={!f.bms}>
          <div class="sh"><Icon name="battery" /> {t('Режим BMS')}
            <div class="grow"></div>
            <label class="switch"><input type="checkbox" bind:checked={f.bms} onchange={() => { if (f.bms) { f.sel.voltage = true; f.sel.current = true; } }} /></label>
          </div>
          {#if f.bms}
            <div class="g2">
              <div><span class="label">{t('Количество ячеек')}</span>
                <input class="input" type="number" min="1" max="32" bind:value={f.cells} />
              </div>
              {#if f.nr}
                <div><span class="label">{t('Поле ячейки в JSON (')}{'{i}'} {t('= номер с 1,')} {'{i0}'} {t('= с 0)')}</span>
                  <input class="input mono" list="jsonfields" placeholder={t('авто, напр. JKBMS.Cell{i}')} bind:value={f.cellPath} />
                </div>
              {/if}
            </div>
            <div class="cells">
              {#each Array.from({ length: cellCount }, (_, i) => i + 1) as i}
                <div class="cell">
                  <span class="mini">Cell {i}</span>
                  <input class="input sm mono" value={f.topics['cell' + i] || defTopic('cell' + i)} oninput={(e) => (f.topics['cell' + i] = e.currentTarget.value)} />
                  {#if f.nr}<input class="input sm mono" list="jsonfields" placeholder={t('поле JSON')} value={f.paths['cell' + i] ?? cellGuess(i) ?? ''} oninput={(e) => (f.paths['cell' + i] = e.currentTarget.value)} />{/if}
                </div>
              {/each}
            </div>
            <div class="faint small">{t('Создаются графики каждой ячейки, общее напряжение и ток, и сводная карточка')} <b>{cellCount}cells_in_1graph</b>{t(': на ней общее напряжение, а при открытии все ячейки на одном графике.')}</div>
            <div class="vals">{#each BMS as d}{@render valueRow(d)}{/each}</div>
          {/if}
        </section>

        <section class="panel sec" class:dim={!f.solar}>
          <div class="sh"><Icon name="sun" /> {t('Солнечные панели')}
            <div class="grow"></div>
            <label class="switch"><input type="checkbox" bind:checked={f.solar} onchange={() => { if (f.solar) for (const d of SOLAR) f.sel[d.key] = true; }} /></label>
          </div>
          {#if f.solar}<div class="vals">{#each SOLAR as d}{@render valueRow(d)}{/each}</div>{/if}
        </section>
      </div>

      <div class="side">
        <section class="panel sec sticky">
          <div class="sh"><Icon name="check" /> {t('Итог')}</div>
          <div class="sum">
            <div><span class="faint">{t('Значений')}</span><b>{values.length}</b></div>
            <div><span class="faint">Node-RED</span><b>{f.nr ? t('да') : t('нет')}</b></div>
          </div>
          <label class="check"><input type="checkbox" bind:checked={f.addToPage} /> {t('Добавить графики в конец страницы «')}{cfg?.openhab?.page}»</label>
          <button class="btn" onclick={preview} disabled={busy || !f.name || !f.ip || !values.length}>
            <Icon name="eye" /> {t('Предпросмотр')}
          </button>
          <button class="btn primary" onclick={apply} disabled={busy || !plan || result?.ok}>
            {#if busy}<Icon name="sync" class="spin" />{:else}<Icon name="zap" />{/if} {t('Создать')}
          </button>
          {#if !plan}<div class="faint small">{t('Сначала посмотрите, что будет создано. Существующие Things, items и блоки не перезаписываются.')}</div>{/if}

          {#if result}
            <div class="steps">
              {#each result.steps as s}
                <div class="step" class:bad={!s.ok}>
                  <Icon name={s.ok ? 'check' : 'warning'} size={14} />
                  <div><div>{s.name}</div>{#if s.msg}<div class="faint small mono">{s.msg}</div>{/if}</div>
                </div>
              {/each}
            </div>
          {/if}
        </section>
      </div>
    </div>

    {#if plan}
      <section class="panel sec planbox">
        <div class="sh"><Icon name="eye" /> {t('Будет создано')}</div>
        {#if plan.warnings?.length}
          <div class="warns">{#each plan.warnings as w}<div><Icon name="warning" size={14} /> {w}</div>{/each}</div>
        {/if}
        <div class="small">Thing <span class="mono">{plan.thingUid}</span> «{plan.thingLabel}» {#if plan.thingExists}<span class="badge warn">{t('уже есть, добавлю каналы')}</span>{:else}<span class="badge ok">{t('новый')}</span>{/if}</div>
        {#if plan.nodered}<div class="small">Node-RED: {plan.nodered}</div>{/if}
        <table>
          <thead><tr><th>Item</th><th>{t('Подпись')}</th><th>{t('Ед.')}</th><th>{t('Топик')}</th><th></th></tr></thead>
          <tbody>
            {#each plan.items as it}
              <tr><td class="mono">{it.name}</td><td>{it.label}</td><td>{it.unit}</td><td class="mono faint">{it.topic}</td>
                <td>{#if it.exists}<span class="badge warn">{t('есть')}</span>{:else}<span class="badge ok">{t('новый')}</span>{/if}</td></tr>
            {/each}
          </tbody>
        </table>
        {#if f.addToPage}
          <div class="small">{t('Блок, который добавится в конец страницы')} {#if plan.blockExists}<span class="badge warn">{t('уже есть, пропущу')}</span>{/if}</div>
          <pre class="yaml mono">{plan.blockYaml}</pre>
        {/if}
      </section>
    {/if}
  </div>
</div>

<style>
  .wrap { display: flex; flex-direction: column; height: 100%; }
  .scroll { flex: 1; overflow: auto; padding: 4px 26px 26px; }
  .cols { display: grid; grid-template-columns: 1fr 320px; gap: 14px; align-items: start; }
  .form { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
  .sec { padding: 16px; display: flex; flex-direction: column; gap: 12px; }
  .sec.dim { opacity: .85; }
  .sh { display: flex; align-items: center; gap: 9px; font-weight: 650; font-size: 14px; }
  .num { width: 22px; height: 22px; border-radius: 7px; display: grid; place-items: center; background: var(--accent-soft); color: var(--accent-text); font-size: 12px; font-family: var(--font-mono); }
  .g2 { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .g3 { display: grid; grid-template-columns: 1.2fr 1fr .8fr; gap: 12px; }
  .small { font-size: 12px; }
  .vals { display: flex; flex-direction: column; gap: 4px; }
  .vrow { padding: 8px 10px; border-radius: var(--radius-md); border: 1px solid transparent; }
  .vrow.on { background: var(--surface-2); border-color: var(--line); }
  .vt { font-weight: 550; }
  .vfields { display: flex; gap: 8px; margin: 8px 0 0 27px; }
  .fcol { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
  .fcol.unit { width: 70px; }
  .fcol.path { width: 220px; }
  .mini { font-size: 10.5px; color: var(--text-faint); }
  .input.sm { height: 30px; font-size: 12px; }
  .iname { font-size: 11px; margin: 5px 0 0 27px; }
  .sample { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .fieldlist { display: flex; flex-wrap: wrap; gap: 6px; max-height: 120px; overflow: auto; }
  .fl { font-size: 11px; padding: 3px 8px; border-radius: 6px; background: var(--bg-sunken); border: 1px solid var(--line); color: var(--text-muted); }
  .fl b { color: var(--accent-text); font-weight: 500; }
  .cells { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 8px; }
  .cell { display: flex; flex-direction: column; gap: 4px; padding: 8px; border-radius: var(--radius-md); background: var(--surface-2); border: 1px solid var(--line); }
  .side { position: sticky; top: 0; }
  .sum { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  .sum div { display: flex; flex-direction: column; padding: 10px; border-radius: var(--radius-md); background: var(--surface-2); }
  .sum b { font-size: 20px; }
  .steps { display: flex; flex-direction: column; gap: 6px; border-top: 1px solid var(--line); padding-top: 10px; }
  .step { display: flex; gap: 8px; font-size: 12px; }
  .step :global(svg) { color: var(--success); flex: none; margin-top: 2px; }
  .step.bad :global(svg) { color: var(--danger-text); }
  .planbox { margin-top: 14px; }
  .warns { display: flex; flex-direction: column; gap: 4px; padding: 10px; border-radius: var(--radius-md); background: var(--warning-soft); color: var(--warning); font-size: 12px; }
  table { width: 100%; border-collapse: collapse; font-size: 12px; }
  th { text-align: left; color: var(--text-faint); font-weight: 500; padding: 6px 8px; border-bottom: 1px solid var(--line); }
  td { padding: 6px 8px; border-bottom: 1px solid var(--line); }
  @media (max-width: 760px) {
    .scroll { padding: 4px 10px 16px; }
    .cols, .g2, .g3 { grid-template-columns: minmax(0, 1fr); }
    .side { position: static; }
    .vfields { flex-wrap: wrap; margin-left: 0; }
    .fcol.path { width: 100%; }
    .fcol.path, .fcol:not(.unit) { flex: 1 1 140px; }
    .iname { margin-left: 0; }
    .sh { flex-wrap: wrap; row-gap: 8px; }
    .sum b { font-size: 18px; }
  }
  .yaml { margin: 0; padding: 12px; background: var(--bg-sunken); border: 1px solid var(--line); border-radius: var(--radius-md); font-size: 11.5px; max-height: 420px; overflow: auto; user-select: text; white-space: pre; }
</style>
