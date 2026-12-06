# SmartHUB

A fast, single-window hub for **openHAB**, **Node-RED** and **MQTT**.
One portable `exe` with no installer: run it on any Windows PC in your local network that can reach your services.

![Dashboard](docs/screenshots/dashboard.png)

The stock openHAB web UI gets slow on a weak server once a page has lots of devices and charts.
SmartHUB reads the same `overview` page and renders it itself: live values arrive as a single event
stream, sparklines are loaded only for visible cards and cached, so the server load barely changes.

> The interface language is currently Russian.

## Features

### Dashboard
- Blocks and cards from your openHAB page (`oh-block`, `oh-label-card`) in a gap-free column layout.
- Current value and a 24-hour sparkline on every card.
- Click a card to open a full chart: ranges from 1 hour to 1 year, drag-to-zoom, min / avg / max.
- Cards with several `actionAnalyzerItems` show all of them on one chart (for example, every battery cell).
- Search across devices and values, collapsible blocks.

![Chart](docs/screenshots/chart.png)

### MQTT Explorer
- Tree of every topic on the broker with search by topic name and payload.
- JSON highlighting, diff against the previous message, live chart for numeric topics.
- Publish messages (QoS, retain) and clear retained messages for a topic or a whole branch.

![MQTT Explorer](docs/screenshots/mqtt-explorer.png)

### Auto-discovery
- Scans your subnets (configurable address range) on port 80.
- Detects Tasmota, ESPHome and Arduino / ESP devices. For Tasmota it also reads the device name, MQTT topic and sensor data.
- **New**, **Current** (already in openHAB) and **Hidden** lists, manual add and remove.
- **Add** opens the wizard with the fields already filled in.

![Auto-discovery](docs/screenshots/discovery.png)

### Add-device wizard
Everything you would normally click through in several places, in one go:

1. **Node-RED** (optional): nodes that split the device JSON (`tele/<topic>/SENSOR`) into one topic per value. JSON fields are matched automatically from a real message. Use an existing flow or create a new one.
2. **Thing** `mqtt:topic:<broker>:<id>` with `mqtt:number` channels (`%.2f`, units).
3. **Items** such as `Name_voltage_1_34` with a `%.2f V` display pattern, linked to the channels.
4. **A block on the `overview` page** with cards and charts. It is appended to the **end** of the page; existing blocks are left byte-for-byte unchanged, and the page is backed up before every write.

Voltage, current, power, energy, frequency, power factor, temperature, humidity and more are supported, plus:
- **BMS mode**: set the number of cells and get a chart per cell, total voltage and current, and an `Ncells_in_1graph` card that draws every cell on one chart;
- **Solar panels**: PV voltage, current, power and daily yield.

A preview shows exactly what will be created, including the YAML of the page block. Existing Things, channels, items and blocks are never overwritten.

![Wizard](docs/screenshots/wizard.png)

![Wizard preview](docs/screenshots/wizard-preview.png)

### Service tabs
The native web UIs of openHAB, Node-RED and any other service (Home Assistant, for example) open as tabs inside the app through a local proxy, so logins and websockets keep working.

## Getting started

1. Download `SmartHub.exe` from **Releases** or build it yourself (see below).
2. Run it. The app opens in its own window using WebView2, which ships with Windows 10 and 11.
3. In **Settings**, enter the addresses of openHAB, Node-RED and your MQTT broker, and an openHAB API token
   (openHAB: user profile → API Tokens).

Files created next to the exe:

| File | Contents |
|---|---|
| `smarthub.config.json` | settings, including the API token: keep this file private |
| `smarthub.discovery.json` | discovered and hidden devices |
| `backups/` | copies of the openHAB page taken before every change |
| `smarthub.log` | log of the last run |

Prefer a browser? Enable it in Settings. The UI is also served at `http://127.0.0.1:8787`.

## Building

Requires [Go](https://go.dev/dl/) 1.22+ and [Node.js](https://nodejs.org/) 20+.

```bat
build.bat
```

or manually:

```bash
cd web
npm install
npm run build
cd ..
go build -ldflags "-H windowsgui -s -w" -o SmartHub.exe .
```

## How it works

- **Go** backend: talks to MQTT directly, to openHAB over REST and server-sent events, and to Node-RED over its Admin API. The web UI is embedded in the exe.
- **Svelte 5** frontend, charts by **uPlot**.
- Compatible with openHAB 4.x, Node-RED 3.x / 4.x and any MQTT broker.

## License

[MIT](LICENSE)
