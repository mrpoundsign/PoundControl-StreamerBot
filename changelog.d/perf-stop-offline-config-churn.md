### Fixed
- Stopped automatic background reconnect retries from rewriting `config.json` via `pc_save_global_settings` or flipping transient status text when Streamer.bot is offline.
- Deduplicated identical consecutive `SaveGlobalSettings` payloads and repeated offline `WebSocket error:` log lines (resetting on manual reconnect, new error messages, or after a successful connection).
