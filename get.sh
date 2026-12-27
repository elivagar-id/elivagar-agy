#!/usr/bin/env bash
set -euo pipefail

# elivagar-agy one-liner installer (Linux / macOS).
#
#   curl -fsSL https://raw.githubusercontent.com/elivagar-id/elivagar-agy/main/get.sh | bash
#
# Downloads the latest release binary (no Go toolchain needed), installs the
# background service + Antigravity integration (App 2.0, IDE, CLI), and the
# Elivagar AGY plugin (embedded in the binary). Falls back to a source build
# only when no release binary matches this platform and Go is available.
#
# Env overrides:
#   ELIVAGAR_AGY_VERSION         pin a release tag (default: latest)
#   ELIVAGAR_AGY_BIN_DIR         install dir (default: ~/.local/bin)
#   ELIVAGAR_AGY_SKIP_CHECKSUM=1 skip SHA-256 verification (NOT recommended)

REPO="elivagar-id/elivagar-agy"
BIN_DIR="${ELIVAGAR_AGY_BIN_DIR:-${HOME}/.local/bin}"
BIN_PATH="${BIN_DIR}/elivagar-agy"

say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || die "curl is required."

OS="$(uname -s)"
ARCH="$(uname -m)"
case "${OS}" in
  Linux)  OS=linux ;;
  Darwin) OS=darwin ;;
  *) die "Unsupported OS: ${OS}. On Windows use \`npx.cmd -y elivagar-agy@latest install\`, get.cmd, or install.cmd." ;;
esac
case "${ARCH}" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "Unsupported architecture: ${ARCH}" ;;
esac

if [[ -n "${ELIVAGAR_AGY_VERSION:-}" ]]; then
  TAG="${ELIVAGAR_AGY_VERSION}"
  BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
else
  TAG="latest"
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
fi
ASSET="elivagar-agy-${OS}-${ARCH}"

say "==> Installing elivagar-agy (${TAG}, ${OS}/${ARCH})..."
mkdir -p "${BIN_DIR}"
TMP_FILE="$(mktemp)"
trap 'rm -f "${TMP_FILE}"' EXIT

if curl -fsSL --retry 2 -o "${TMP_FILE}" "${BASE_URL}/${ASSET}"; then
  # Verify SHA-256 checksum. Fail closed: a missing/unreadable SHA256SUMS.txt
  # or a missing entry for this asset aborts the install, unless the user
  # explicitly opts out with ELIVAGAR_AGY_SKIP_CHECKSUM=1.
  if [[ "${ELIVAGAR_AGY_SKIP_CHECKSUM:-}" == "1" ]]; then
    say "WARNING: ELIVAGAR_AGY_SKIP_CHECKSUM=1 — skipping SHA-256 verification."
    say "WARNING: the downloaded binary will be installed WITHOUT integrity checks."
  else
    SUMS="$(curl -fsSL "${BASE_URL}/SHA256SUMS.txt")" \
      || die "Could not download ${BASE_URL}/SHA256SUMS.txt — refusing to install an unverified binary. Set ELIVAGAR_AGY_SKIP_CHECKSUM=1 to skip verification (not recommended)."
    EXPECTED="$(printf '%s\n' "${SUMS}" | awk -v a="${ASSET}" '$2 == a || $2 == "*"a {print $1; exit}')"
    [[ -n "${EXPECTED}" ]] \
      || die "No checksum entry for ${ASSET} in SHA256SUMS.txt — refusing to install an unverified binary. Set ELIVAGAR_AGY_SKIP_CHECKSUM=1 to skip verification (not recommended)."
    # || true: with pipefail, a missing sha256sum (stock macOS) exits 127 and
    # would abort here before the shasum fallback below; keep the fallback reachable.
    ACTUAL="$(sha256sum "${TMP_FILE}" 2>/dev/null | awk '{print $1}' || true)"
    [[ -z "${ACTUAL}" ]] && ACTUAL="$(shasum -a 256 "${TMP_FILE}" 2>/dev/null | awk '{print $1}' || true)"
    [[ -n "${ACTUAL}" ]] \
      || die "No SHA-256 tool found (need sha256sum or shasum) — refusing to install an unverified binary. Set ELIVAGAR_AGY_SKIP_CHECKSUM=1 to skip verification (not recommended)."
    [[ "${ACTUAL}" == "${EXPECTED}" ]] || die "Checksum mismatch for ${ASSET} — aborting."
    say "✓ Checksum verified"
  fi
  install -m 755 "${TMP_FILE}" "${BIN_PATH}"
  say "✓ Downloaded release binary: ${BIN_PATH}"
else
  say "No prebuilt binary for ${OS}/${ARCH} — trying a source build..."
  command -v go >/dev/null 2>&1 || die "No release binary and Go is not installed. Install Go 1.26+ from https://go.dev/dl/ and re-run."
  command -v git >/dev/null 2>&1 || die "git is required for the source fallback."
  SRC_DIR="$(mktemp -d)"
  trap 'rm -rf "${SRC_DIR}" "${TMP_FILE}"' EXIT
  if [[ "${TAG}" != "latest" ]]; then
    # Honor the pinned version in the source fallback too, not main HEAD.
    git clone --depth 1 --branch "${TAG}" "https://github.com/${REPO}.git" "${SRC_DIR}"
  else
    git clone --depth 1 "https://github.com/${REPO}.git" "${SRC_DIR}"
  fi
  (
    cd "${SRC_DIR}"
    rm -rf internal/plugin/dist
    mkdir -p internal/plugin/dist
    cp -r plugin/. internal/plugin/dist/
    go build -trimpath -ldflags="-s -w" -o "${BIN_PATH}" ./cmd/elivagar-agy
  )
  chmod 755 "${BIN_PATH}"
  say "✓ Built from source: ${BIN_PATH}"
fi

say "==> Installing background service & Antigravity integration (App 2.0 / IDE / CLI)..."
"${BIN_PATH}" install --sync

say "==> Installing Elivagar AGY plugin..."
"${BIN_PATH}" install-plugin

say "==> Running diagnostics..."
"${BIN_PATH}" doctor || true

say ""
say "Ready!"
say "  1. Open Antigravity (App 2.0 or IDE) -> Elivagar AGY sidecar"
say "  2. Pick a provider preset, click Detect Local (Ollama/LM Studio), or Sign in with ChatGPT."
say "  3. Save & Apply and restart Antigravity once — your models appear in the picker, Orchestrator, and Executor."
if [[ ":${PATH}:" != *":${BIN_DIR}:"* ]]; then
  say ""
  say "Note: add ${BIN_DIR} to PATH to run \`elivagar-agy\` from a terminal:"
  say "  export PATH=\"${BIN_DIR}:\$PATH\""
fi