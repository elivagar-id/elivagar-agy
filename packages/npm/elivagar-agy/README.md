# elivagar-agy (npm installer)

Installs [elivagar-agy](https://github.com/elivagar-id/elivagar-agy), an independent Élivagar/BYOK plugin for Google Antigravity, and its local gateway, without a Go toolchain and without `curl | bash` or `irm | iex`.

```bash
npx -y elivagar-agy@latest install
```

Before installing, save your work. Setup may reopen Antigravity and add the binary directory to your user PATH. To keep the current session open, run `npx -y elivagar-agy@latest install --no-restart` and reopen Antigravity yourself later. On Windows, the running gateway can set user-level endpoint variables even before you add your first model.

[Privacy policy](https://github.com/elivagar-id/elivagar-agy/blob/main/PRIVACY.md) · [Code signing policy](https://github.com/elivagar-id/elivagar-agy/blob/main/docs/CODE_SIGNING.md)

What it does:

1. Downloads the release binary for your platform from the matching [GitHub release](https://github.com/elivagar-id/elivagar-agy/releases).
2. Verifies its SHA-256 against the release's `SHA256SUMS.txt`. A missing or mismatching checksum aborts the install (override only with `ELIVAGAR_AGY_SKIP_CHECKSUM=1`, not recommended).
3. Installs it to `~/.local/bin` (`%LOCALAPPDATA%\elivagar-agy\bin` on Windows), the same place as `get.sh` and `get.ps1`.
4. Runs `elivagar-agy install --sync`, `elivagar-agy install-plugin`, `elivagar-agy fix` and `elivagar-agy doctor`: background service, Antigravity integration, Elivagar AGY plugin, then a check that repairs what is safe to repair.

Then open Antigravity: **Plugins → Elivagar AGY → Open in Side Pane**, click **Connect with Élivagar**, and approve the code in the browser. Full step-by-step guide: <https://elivagar.id/dashboard/antigravity>. Run `elivagar-agy verify` to check that your models show up. Running the same command again updates elivagar-agy and keeps your config. If something cannot be repaired automatically, `elivagar-agy report` prepares a redacted report you can send (nothing is sent automatically).

| Option / variable | Effect |
| --- | --- |
| `--no-restart` | Skip reopening Antigravity after setup |
| `ELIVAGAR_AGY_NO_MODIFY_PATH=1` | Leave your PATH unchanged |
| `--binary-only` | Only download and verify the binary; skip the service, integration and plugin setup |
| `ELIVAGAR_AGY_VERSION=vX.Y.Z` | Install a specific release (default: the release matching this package version) |
| `ELIVAGAR_AGY_BIN_DIR=<dir>` | Install directory |
| `ELIVAGAR_AGY_SKIP_CHECKSUM=1` | Skip SHA-256 verification (not recommended) |

The package has no dependencies and no `postinstall` script; everything happens when you run the command. Any command other than `install` runs the installed binary, so `npx elivagar-agy doctor` also works.

Requires Node.js 18 or newer. Windows arm64 has no published build yet.

Note on Windows 11 Smart App Control: `npx` avoids `irm | iex` / `.ps1` script blocks and verifies `SHA256SUMS.txt`, but it launches the same release `elivagar-agy.exe`, which is not yet Authenticode-signed. See [Windows troubleshooting](https://github.com/elivagar-id/elivagar-agy/blob/main/docs/CROSS_PLATFORM.md) for details.

To remove the integration, run `elivagar-agy uninstall`. Review the [removal instructions](https://github.com/elivagar-id/elivagar-agy/blob/main/PRIVACY.md#installation-and-removal) before removing saved data.

License: MIT (included in the npm package).
