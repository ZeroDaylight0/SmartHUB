<div align="center">

<img src="docs/logo.svg" width="88" alt="SmartHub logo">

# SmartHub

**One fast window for openHAB, Node-RED and MQTT**

Live dashboard, MQTT explorer, network discovery and a wizard that adds a new device to openHAB and Node-RED in one go.

[![Release](https://img.shields.io/github/v/release/ZeroDaylight0/SmartHUB?color=7b4cf5&label=release&style=flat-square)](https://github.com/ZeroDaylight0/SmartHUB/releases/latest)
[![Web demo](https://img.shields.io/github/actions/workflow/status/ZeroDaylight0/SmartHUB/pages.yml?branch=main&label=web%20demo&style=flat-square)](https://zerodaylight0.github.io/SmartHUB/)
[![Platform](https://img.shields.io/badge/Windows%2010%20%C2%B7%2011-1b1528?style=flat-square)](#download)
[![openHAB](https://img.shields.io/badge/openHAB-4.x-e64a19?style=flat-square)](https://www.openhab.org)
[![License: MIT](https://img.shields.io/badge/license-MIT-2fb67c?style=flat-square)](LICENSE)

### [⬇ Download](#download) · [▶ Try it in the browser](https://zerodaylight0.github.io/SmartHUB/) · [Русский](#русский)

![SmartHub demo: live dashboard, a chart over three days, MQTT explorer, a network scan and a new device added by the wizard](docs/demo.gif)

</div>

<table>
<tr>
<td width="33%" valign="top">

### Fast on a weak server
Reads your openHAB `overview` page and draws it itself. Live values come as one event stream, charts are cached, so the server barely notices.

</td>
<td width="33%" valign="top">

### A device in one minute
Name and IP in, and the wizard creates the Node-RED nodes, Thing, channels, items, links and charts. Nothing that already exists is overwritten.

</td>
<td width="33%" valign="top">

### One portable exe
About 9 MB, no installer, no runtime to set up. Runs on any Windows PC in your network and opens in its own window.

</td>
</tr>
</table>

## Features

### Dashboard
- **Your page, faster.** Blocks and cards from your openHAB page (`oh-block`, `oh-label-card`) in a column layout without gaps.
- **Live values and sparklines.** Every card shows the current value and the last 24 hours.
- **Full charts.** Click a card for a chart from 1 hour to 1 year, with drag-to-zoom and min, average and max. Download the shown period as CSV (opens in Excel).
- **Favourites.** Pin any card and it appears in a Favourites block at the top. Each card also shows how much the value changed over the day.
- **Many series on one chart.** Cards with several `actionAnalyzerItems` draw them together, for example every battery cell.
- **Search and folding.** Find a device or a value (press `/`), collapse the blocks you don't need.
- **Keyboard.** `Alt+1…4` switch screens, `Alt+0` opens the settings.
- **Light or dark, Russian or English.** Switch the theme (dark, light or follow the system) and the language in the side panel.

### MQTT Explorer
- **Every topic as a tree**, with search by topic and by payload.
- **Readable payloads.** JSON highlighting, a diff against the previous message and a live chart for numeric topics.
- **Publish and clean up.** Send messages with QoS and retain, clear a retained message or a whole branch.

### Auto-discovery
- **Scans your subnets** on port 80 and finds Tasmota, ESPHome and Arduino / ESP devices. For Tasmota it also reads the name, MQTT topic and sensor data.
- **New, Current and Hidden** lists, so devices already in openHAB stay out of the way. Add or remove devices by hand.
- **Add** opens the wizard with everything already filled in.

### Add-device wizard
Everything you would normally click through in four places, at once:

1. **Node-RED** (optional): nodes that split the device JSON (`tele/<topic>/SENSOR`) into one topic per value. JSON fields are matched from a real message. Use an existing flow or create a new one.
2. **Thing** `mqtt:topic:<broker>:<id>` with `mqtt:number` channels, `%.2f` and units.
3. **Items** such as `Name_voltage_1_34` with a `%.2f V` pattern, linked to the channels.
4. **A block on the `overview` page** with cards and charts, appended to the end. Existing blocks stay byte-for-byte the same, and the page is backed up before every write.

Voltage, current, power, energy, frequency, power factor, temperature, humidity and more, plus:
- **BMS mode**: set the number of cells and get a chart per cell, total voltage and current, and an `Ncells_in_1graph` card with every cell on one chart.
- **Solar panels**: PV voltage, current, power and daily yield.

A preview shows exactly what will be created, including the YAML of the page block.

### Service tabs
openHAB, Node-RED and any other web UI (Home Assistant, for example) open as tabs inside the app through a local proxy, so logins and websockets keep working.

## Screenshots

| Dashboard | Many series on one chart |
| :---: | :---: |
| ![Dashboard](docs/screenshots/dashboard.png) | ![Chart](docs/screenshots/chart.png) |
| **MQTT Explorer** | **Auto-discovery** |
| ![MQTT Explorer](docs/screenshots/mqtt-explorer.png) | ![Auto-discovery](docs/screenshots/discovery.png) |
| **Wizard: BMS mode** | **Wizard: preview** |
| ![Wizard](docs/screenshots/wizard.png) | ![Wizard preview](docs/screenshots/wizard-preview.png) |

## Download

Get `SmartHub.exe` from [Releases](https://github.com/ZeroDaylight0/SmartHUB/releases/latest).

| System | File |
| --- | --- |
| Windows 10/11, 64-bit | [`SmartHub.exe`](https://github.com/ZeroDaylight0/SmartHUB/releases/latest/download/SmartHub.exe) |
| Android 8+ | [`SmartHub.apk`](https://github.com/ZeroDaylight0/SmartHUB/releases/latest/download/SmartHub.apk) |

1. Run `SmartHub.exe`. It opens in its own window using WebView2, which ships with Windows 10 and 11.
2. In **Settings**, enter the addresses of openHAB, Node-RED and your MQTT broker, and an openHAB API token (openHAB: user profile → API Tokens).

The build is not code-signed. If SmartScreen appears, click **More info → Run anyway**.

Files created next to the exe:

| File | Contents |
| --- | --- |
| `smarthub.config.json` | settings, including the API token: keep this file private |
| `smarthub.discovery.json` | discovered and hidden devices |
| `backups/` | copies of the openHAB page taken before every change |
| `smarthub.log` | log of the last run |

Prefer a browser? Turn it on in Settings. The interface is also served at `http://127.0.0.1:8787`.

## Android app

The full SmartHub on your phone, no PC needed. The app carries the same engine as the exe (MQTT, openHAB, Node-RED, discovery and the wizard) and the same interface, adapted to a small screen.

1. Install `SmartHub.apk` (allow installs from your browser or file manager when asked).
2. Enter your openHAB, Node-RED and MQTT addresses in **Settings**, or move them from the PC: **Settings → Export settings** on the PC (or take `smarthub.config.json` next to the exe), send the file to the phone and use **Settings → Import from file** in the app.

The phone has to be in the same network as openHAB, Node-RED and the broker, just like the PC.

The PC version can also be opened from a phone browser: turn on **Phone access** in Settings and set a password there. Other devices have to log in with it; the PC itself never asks. Without a password, access from other devices stays closed.

SmartHub only answers its own page: other web sites open in your browser cannot send it commands, and the openHAB token and MQTT password are never sent to the page.

## Live demo

[zerodaylight0.github.io/SmartHUB](https://zerodaylight0.github.io/SmartHUB/) runs the real interface in the browser with sample data: a small solar setup with an inverter, a charge controller, a LiFePO4 battery and a climate sensor. You can open charts, browse and publish MQTT messages, run a network scan and add a device with the wizard. Nothing is saved or sent anywhere.

The demo opens in Russian; switch it to English in the side panel.

## Building

You need [Go](https://go.dev/dl/) 1.25+ and [Node.js](https://nodejs.org/) 22+.

```sh
cd web
npm ci
npm run build          # the interface embedded in the exe
cd ..
go build -trimpath -ldflags "-H windowsgui -s -w" -o SmartHub.exe .
```

On Windows, `build.bat` does all of this.

`npm run demo` (in `web`) opens the interface with sample data in a normal browser, without the Go backend or any real services. `npm run build:demo` builds the static page that GitHub Pages serves.

The Android app lives in `android/` (Java, a single WebView). The engine is this Go program, built for the phone and packed as `libsmarthub.so`; the app starts it and opens its interface. To build it you need Gradle 8.14 and the Android SDK:

```sh
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o android/app/src/main/jniLibs/arm64-v8a/libsmarthub.so .
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o android/app/src/main/jniLibs/armeabi-v7a/libsmarthub.so .
gradle -p android assembleRelease
```

The release APK is signed with a key from the `SMARTHUB_KEYSTORE*` environment variables (see `.github/workflows/release.yml`); the key is never stored in the repository.

New releases are built by GitHub Actions: change `version` in `main.go` and push to `main`. Each release has `SmartHub.exe` and `SmartHub.apk`.

## How it works

- **Go** backend: MQTT directly, openHAB over REST and server-sent events, Node-RED over its Admin API. The web interface is embedded in the exe.
- **Svelte 5** frontend, charts by **uPlot**, native window through **WebView2**.
- Works with openHAB 4.x, Node-RED 3.x / 4.x and any MQTT broker.

## License

[MIT](LICENSE)

---

## Русский

SmartHub — быстрое окно для openHAB, Node-RED и MQTT. Один переносимый exe без установки, работает на любом ПК с Windows в локальной сети.

- **Дашборд**: блоки и карточки со страницы openHAB `overview` без пустых мест, живые значения, графики за сутки на каждой карточке, полный график от часа до года с выгрузкой в CSV, все ячейки батареи на одном графике. Избранные карточки (значок булавки) собираются в блок «Избранное» сверху, на карточке видно изменение за сутки. `/` открывает поиск, `Alt+1…4` переключают экраны, `Alt+0` открывает настройки. Тёмная, светлая или системная тема и английский язык интерфейса переключаются в боковой панели.
- **MQTT Explorer**: дерево топиков с поиском по названию и содержимому, подсветка JSON, сравнение с прошлым сообщением, графики числовых топиков, публикация и удаление retained.
- **Автообнаружение**: сканирует подсети на порту 80, находит Tasmota, ESPHome и Arduino, делит на новые, текущие и скрытые, добавление вручную.
- **Автодобавление**: по имени и IP создаёт узлы Node-RED, Thing, каналы, items, связи и блок с графиками в конце страницы `overview`. Режимы BMS и солнечных панелей. Ничего существующего не перезаписывается, страница сохраняется в `backups/` перед каждым изменением.
- **Вкладки сервисов**: родные интерфейсы openHAB, Node-RED и Home Assistant внутри окна.

**Android**: полноценный SmartHub на телефоне, без компьютера. Внутри тот же движок и тот же интерфейс. Настройки можно перенести с ПК: «Настройки → Экспорт настроек» на ПК и «Импорт из файла» в приложении.

Скачать: [Releases](https://github.com/ZeroDaylight0/SmartHUB/releases/latest). Попробовать в браузере: [демо](https://zerodaylight0.github.io/SmartHUB/).
