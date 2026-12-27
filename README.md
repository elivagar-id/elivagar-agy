# Elivagar AGY for Google Antigravity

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

**Windows** (recommended with Node.js 18+ — use `npx.cmd` so PowerShell does not block `npx.ps1` under `ExecutionPolicy`; works in both PowerShell and Command Prompt):

```powershell
npx.cmd -y elivagar-agy@latest install
```

Fallback if Node.js is unavailable (zero `.ps1`; Windows 11 Smart App Control may still block unsigned `elivagar-agy.exe` until releases are Authenticode-signed):

```cmd
curl.exe -fsSL https://raw.githubusercontent.com/elivagar-id/elivagar-agy/main/get.cmd -o "%TEMP%\elivagar-agy-get.cmd" && "%TEMP%\elivagar-agy-get.cmd"
```

```powershell
curl.exe -fsSL https://raw.githubusercontent.com/elivagar-id/elivagar-agy/main/get.cmd -o "$env:TEMP\elivagar-agy-get.cmd"; if ($?) { & "$env:TEMP\elivagar-agy-get.cmd" }
```

Downloads the release for your OS, verifies its SHA-256, installs the background service and the Antigravity plugin, and syncs the integration. Run it again to update; your configuration is kept.

## Connect Élivagar (panduan singkat, tanpa API key)

Paling mudah — login lewat browser:

1. **Pasang** di komputer kamu (sekali saja): `npx -y elivagar-agy@latest install`, lalu buka/tutup ulang Antigravity.
2. Di Antigravity buka **Plugins → Elivagar AGY → Open in Side Pane**.
3. Klik **Connect with Élivagar**. Browser terbuka ke halaman Élivagar.
4. Login (kalau belum), pastikan kodenya sama dengan yang di panel, lalu klik **Hubungkan perangkat**.
5. Kembali ke panel — status berubah **Connected**, model Élivagar otomatis tersinkron, dan Antigravity dimuat ulang sendiri supaya model langsung muncul di pemilih model.

Panduan bergambar/langkah lengkap ada di dashboard: <https://elivagar.id/dashboard/antigravity> (menu **Elivagar AGY**), setelah login. Halaman itu juga menampilkan ringkasan saldo, pemakaian, daftar perangkat, dan tombol cabut akses.

Dari terminal (tanpa membuka panel):

```bash
npx -y elivagar-agy@latest connect
```

Panel **Account** menampilkan saldo, pemakaian 30 hari, paket aktif, dan perangkat yang terhubung. Koneksi ini hanya memberi akses inference + baca akun, dan bisa dicabut kapan pun dari dashboard.

## Monitor & widget Élivagar (khusus akun/API key Élivagar)

- Tab **Account** menampilkan monitor **live** Élivagar: saldo, request, token, cache hit, TTFT, latency, model terakhir, plus pemakaian 30 hari & perangkat. Hanya request yang lewat provider/key **Élivagar** yang dihitung — provider lain tidak dicatat di sini.
- Ada toggle **“Tampilkan widget ringkas di bawah kotak chat (eksperimental)”** di tab Account. Widget ini hanya menampilkan data akun/API key Élivagar (saldo, cache hit, token, model terakhir) dan **off by default**.
- Widget inline di-attach ke renderer Antigravity lewat debug port yang **sudah berjalan** (mis. launcher debug milik `agy-context-dashboard`); Elivagar AGY tidak pernah meluncurkan/menutup Antigravity sendiri, tidak memodifikasi `app.asar`, memakai shadow DOM + id sendiri, dan diletakkan di bawah kotak chat dan menghindari tumpang tindih dengan panel `agy-context-dashboard`.
- Kalau Antigravity dijalankan tanpa debug port, widget tidak bisa tampil (hint di tab Account akan menjelaskan); side panel tetap berfungsi penuh.
- **Ikon model**: katalog Antigravity membawa `iconDetails.uri` lokal untuk Elivagar/Elivagar Flash (logo resmi Elivagar), Muse (ikon Meta sesuai mapping model), DeepSeek, Qwen, dan GLM — tanpa request eksternal. Bisa dimatikan lewat toggle **“Tampilkan ikon brand model di picker Antigravity”** di tab Account (default aktif).

### Cara manual (API key)

Kalau lebih suka API key sendiri: buat di <https://elivagar.id/dashboard> → **Kunci API**, lalu di panel **Connect** pilih preset **Élivagar**, tempel key, dan **Save & Apply**. Atau:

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
| Windows | Autostart `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (`elivagar-agy serve --supervise`), user env vars, log `%APPDATA%\elivagar-agy\logs\gateway.log` |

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
