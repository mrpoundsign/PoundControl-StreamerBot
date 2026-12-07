<p align="center">
  <img src="assets/logo.svg" alt="PoundControl-StreamerBot Logo" width="128" height="128" />
</p>

# PoundControl-StreamerBot

A sandboxed WebAssembly (`.wasm`) [Streamer.bot](https://streamer.bot/) plugin for [PoundControl](https://github.com/mrpoundsign/PoundControl), connecting directly to Streamer.bot's built-in **WebSocket Server** (`ws://` / `wss://`) with optional SHA-256 salt/challenge authentication, live action/global variable dropdowns, and real-time event updates.

## Actions Included (5)

- **Run Action** (`Keypad` & `Encoder`) — Executes any Streamer.bot action (selected from a live searchable dropdown) with optional JSON `args` and rotary encoder `ticks` forwarding.
- **Execute Code Trigger** (`Keypad`) — Fires a Streamer.bot Custom Code Trigger by name with optional JSON `args`.
- **Global Variable** (`Keypad`) — Displays a live Streamer.bot persisted or temporary global variable on the tile (updated in real time via `Misc.GlobalVariableUpdated`), with an optional press action.
- **Active Viewers** (`Keypad`) — Displays the active viewer count across connected broadcaster platforms on a configurable polling interval; press to refresh immediately.
- **Custom WebSocket Request** (`Keypad`) — Sends any raw Streamer.bot WebSocket request type and JSON payload.

## Building

Requires **Go 1.27+**.

### Windows (PowerShell)
```powershell
.\build.ps1
```

### Linux / macOS / WSL
```bash
./build.sh
```

Output is written to `build/bin/poundcontrol-streamerbot.wasm`.

## Setup

### 1. Enable Streamer.bot WebSocket Server
1. Open **Streamer.bot** → **Servers/Clients** → **WebSocket Server**.
2. Enable **Auto Start** and start the server (default host `127.0.0.1`, port `8080`, endpoint `/`).
3. Optionally enable **Authentication** and set a password.

### 2. Install & Configure in PoundControl
1. Install `build/bin/poundcontrol-streamerbot.wasm` via **Settings → Plugins → Install Local .wasm...** (or add `build/bin/` as an extra WebAssembly path).
2. Open **Settings → Streamer.bot** (via the gear icon next to the **Streamer.bot** category in the Action Catalog, or **Plugins → Configure**).
3. Enter your **Password** if authentication is enabled, then click **Connect / Reconnect**.
4. **Dual-PC / LAN Setup:** By default the sandbox allows `127.0.0.1` and `localhost`. To connect to Streamer.bot on another PC (e.g. `192.168.1.50:8080`), open **Settings → Plugins**, click **Allowed Hosts** on the **Streamer.bot** card, and add `192.168.1.50:8080` (or `stream-pc.local`).
