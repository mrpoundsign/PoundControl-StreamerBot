# Changelog

## [Unreleased]

## v0.1.1 — 2026-12-24

### Fixed
- Stopped automatic background reconnect retries from rewriting `config.json` via `pc_save_global_settings` or flipping transient status text when Streamer.bot is offline.
- Deduplicated identical consecutive `SaveGlobalSettings` payloads and repeated offline `WebSocket error:` log lines (resetting on manual reconnect, new error messages, or after a successful connection).

## v0.1.0 — 2026-12-06

### Added
- **Initial Sandboxed WebAssembly (`.wasm`) Streamer.bot Plugin**:
  - Connects directly to Streamer.bot's built-in **WebSocket Server** (`ws://` / `wss://`) with optional SHA-256 salt/challenge authentication (`password` stored in OS keyring) and automatic reconnect backoff.
  - Subscribes to `Misc.GlobalVariableUpdated` events and populates live searchable Action & Global Variable dropdowns via `pc_set_dynamic_options`.
  - Added 5 actions: **Run Action** (`Keypad` & `Encoder` with `ticks` arg), **Execute Code Trigger**, **Global Variable** (live tile readout + optional press action), **Active Viewers** (configurable polling + press refresh), and **Custom WebSocket Request**.
  - Supports local (`127.0.0.1`, `localhost`) out of the box and remote/LAN dual-PC setups via PoundControl's **Settings → Plugins → Allowed Hosts** approval modal.
