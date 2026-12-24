# elivagar-agy Agent Guidelines

When the user asks about `elivagar-agy` gateway health, cache hit rate, latency, active model routing, or configured models, prefer the read-only MCP tools `byom_status`, `byom_stats`, `byom_routes`, and `byom_models` (or direct them to the **Elivagar AGY** sidecar panel).

When automating provider setup, updates, or diagnostics via CLI, prefer non-interactive flags (`elivagar-agy presets --json`, `elivagar-agy doctor --json`, `elivagar-agy update --check --json`, `elivagar-agy update --yes --json`, `elivagar-agy detect-local --add --sync --json`, `elivagar-agy add-provider --api-key-env ... --sync --json`, `elivagar-agy test-tools --provider <id> --json`). Use `--account-id` for providers that require it, such as Workers AI. HTTP updates (`POST /api/v1/update/apply` / Studio) always use the build-time official repository (`elivagar-id/elivagar-agy` by default) and reject repository overrides; only explicit CLI `elivagar-agy update --repo owner/repo` permits overriding it (with a security warning). `export-config` exports redacted JSON or base64; `import-config` accepts merge/replace and optionally `--sync`. Credential values and local access-control flags are cleared in exports; import preserves existing secrets only for matching providers at the same origin. Never echo raw API keys in logs or replies.

When a bug persists, follow the `elivagar-agy` skill's bug-report playbook (full version: `LLM_GUIDE.md` at the repo root): strictly opt-in, filter out external causes, check for updates, investigate install origin, redact all secrets/personal data, and get explicit user approval on the full draft before filing a `gh` issue or the email fallback.

Do not claim to be a specific model or persona unless explicitly verified from the active session settings.

## Subagent model selection (Élivagar)

Antigravity defaults the built-in `browser` subagent to native Gemini Flash, which bypasses the Élivagar gateway and uses Google quota. When the active chat model is an Élivagar model, do not spawn the browser subagent on native `flash`. Call `invoke_subagent` for the browser subagent with `Model: "inherit"` (or the active Élivagar model name) so the child runs on Élivagar and the gateway's Subagent modes routing still applies. The same applies to other subagents unless the user explicitly asks for a native Gemini model.
