# Élivagar Connector for Antigravity

**Use Élivagar models inside Google Antigravity — App, IDE and the `agy` CLI.**

A local gateway + sidecar panel that adds Élivagar (and any other provider you choose) to Antigravity's model picker, Orchestrator, Executor and `/swarm`. No Google binaries are patched: it rides Antigravity's supported shell hook, plugin and settings interfaces.

> Unofficial project. Not affiliated with or endorsed by Google. Antigravity itself stays unmodified — see [Account safety and Antigravity Terms](#account-safety-and-antigravity-terms).

## Install

**Any OS with Node.js 18+ (recommended):**

```bash
npx -y elivagar-agy@latest install
```

**Linux / macOS (no Node.js needed):**

```bash
curl -fsSL https://raw.githubusercontent.com/elivagar-id/elivagar-agy/main/get.sh | bash
```

**Windows:**

```powershell
irm https://raw.githubusercontent.com/elivagar-id/elivagar-agy/main/get.ps1 | iex
```

Downloads the release for your OS, verifies its SHA-256, installs the background service and the Antigravity plugin, and syncs the integration. Run it again to update; your configuration is kept.

## Connect Élivagar

1. Create an API key in the Élivagar dashboard: <https://elivagar.id/dashboard> → API keys.
2. Open **Élivagar Connector** inside Antigravity (Plugins), or open `http://127.0.0.1:24180/studio`.
3. In **Connect**, the **Élivagar** preset is already selected — paste your API key; the panel then fetches the live catalogue, pick your models and **Save & Apply**.
4. Quit Antigravity completely and reopen it. Pick a `byom/...` model in the model picker, or in Orchestrator/Executor settings.

Or from the CLI:

```bash
export ELIVAGAR_API_KEY="elv_..."
elivagar-agy add-provider --preset elivagar --api-key-env ELIVAGAR_API_KEY --sync
```

Default catalog notes:

- Base URL: `https://api.elivagar.id/v1` (OpenAI-compatible, bearer auth).
- `deepseek-v4.1-flash-1017-fast` — 1M context, reasoning (`low`/`medium`/`high`), tools, vision. (Use this as the coding default; `deepseek-v4.1-flash-1214-fast` accepts auto tool choice but its upstream currently rejects forced `tool_choice`.)
- `elivagar-flash` — cheaper, no reasoning, tools.
- More models, pricing and cached-input rates: <https://elivagar.id/models>.

## Useful commands

```bash
elivagar-agy status              # live gateway status
elivagar-agy doctor              # health, sync state, live probes
elivagar-agy verify              # will my models show up?
elivagar-agy fix                 # repair what is safe to repair
elivagar-agy update              # SHA-256 verified self-update (keeps config)
elivagar-agy uninstall [--purge] # remove service and integration settings
```

Service locations:

| OS | Service |
|---|---|
| Linux | `systemd --user` unit `elivagar-agy.service` |
| macOS | LaunchAgent `id.elivagar.agy` |
| Windows | Startup entry `elivagar-agy.vbs`, user env vars |

Config vault: `~/.config/elivagar-agy/config.json` on Linux (`~/Library/Application Support/elivagar-agy/config.json` on macOS, `%AppData%\elivagar-agy\config.json` on Windows). Set `ELIVAGAR_AGY_CONFIG_DIR` to move it.

## Account safety and Antigravity Terms

Review [Antigravity's terms](https://antigravity.google/terms/) and the terms of any model provider you connect. Antigravity's terms (revised 1 Dec 2026) permit running the unmodified Antigravity harness through supported interfaces — including third-party UIs via ACP, custom agents, MCP servers, skills, rules, hooks and plugins — while prohibiting sharing/pooling Antigravity entitlements, using Antigravity credentials outside the official runtime, and repurposing the harness as a raw model proxy.

This project:

- never patches Antigravity binaries and does not extract Google credentials;
- connects Élivagar (and optional providers you configure) as third-party models — your prompts and code sent to those providers are subject to their terms and privacy policies;
- is for individual use with your own Élivagar API key.

Optional Orchestrator mode changes the model roles and experiment data the client receives; it does not change your Google subscription. Violations can lead to Antigravity access suspension with an appeal path, separate from your wider Google account.

## Relationship to agy-byom

Élivagar Connector is a fork of [agy-byom](https://github.com/minhdevtry/agy-byom) (MIT). The Antigravity hook/plugin mechanics and the multi-provider engine come from that project; this fork rebrands the connector, adds the Élivagar preset, its own update channel and releases, and tracks upstream through `upstream/main`. Upstream documentation under `docs/` is kept as reference and may describe upstream defaults.

## License

MIT — see [LICENSE](LICENSE) and [plugin/THIRD_PARTY_NOTICES.md](plugin/THIRD_PARTY_NOTICES.md).
