#!/usr/bin/env node
'use strict';
const os = require('node:os');
const path = require('node:path');
const fs = require('node:fs');
const { spawnSync } = require('node:child_process');
const { defaultBinDir, binaryName } = require('../lib/platform');
const { installBinary, runSetup } = require('../lib/install');
const { ensureOnPath } = require('../lib/path');
const pkg = require('../package.json');

const { env } = process;

const HELP = `elivagar-agy installer (npm)

  npx -y elivagar-agy@latest install [--binary-only]   Download, verify and install elivagar-agy, then set up the service,
                                                    Antigravity integration and the BYOM Studio plugin
                                                    (on Windows PowerShell, use npx.cmd instead of npx)
  elivagar-agy <command> ...                           Any other command runs the installed elivagar-agy binary

  --binary-only   Only download and verify the binary; skip the service, integration and plugin setup
  --no-restart    Do not quit and reopen Antigravity afterwards (by default a running Antigravity is
                  closed normally and reopened so it loads your models)

Environment:
  ELIVAGAR_AGY_VERSION=vX.Y.Z   Install a specific release (default: the release matching this package)
  ELIVAGAR_AGY_BIN_DIR=<dir>    Install directory (default: ~/.local/bin, %LOCALAPPDATA%\\elivagar-agy\\bin on Windows)
  ELIVAGAR_AGY_SKIP_CHECKSUM=1  Skip SHA-256 verification (not recommended)
  ELIVAGAR_AGY_NO_MODIFY_PATH=1 Do not add the install directory to your PATH
`;

function printNextSteps(log, pathResult, binDir) {
  log('\nReady!');
  if (pathResult && pathResult.status === 'added') {
    log(`  PATH: added ${binDir} (${pathResult.detail}). Open a new terminal to use \`elivagar-agy\` directly.`);
  } else if (pathResult && pathResult.status === 'failed') {
    log(`  PATH: could not update it (${pathResult.detail}). Add ${binDir} to PATH yourself to run \`elivagar-agy\` from a terminal.`);
  } else if (pathResult && pathResult.status === 'skipped') {
    log(`  PATH: left alone (${pathResult.detail}). Add ${binDir} to PATH to run \`elivagar-agy\` from a terminal.`);
  }
  log('Next:');
  log('  - No provider yet? `elivagar-agy presets` lists ready-made ones, `elivagar-agy add-provider --help` shows how to add yours (or use BYOM Studio inside Antigravity).');
  log('  - Plain `agy` in a terminal needs the gateway environment: start it with `elivagar-agy agy`.');
  log('  - Check anytime that your models show up: `elivagar-agy verify`. Something wrong: `elivagar-agy fix`, then `elivagar-agy report`.');
  log('  - Antigravity was reopened for you if it was running; if you passed --no-restart, quit it completely and reopen it.');
}

function run(bin, args) {
  const r = spawnSync(bin, args, { stdio: 'inherit' });
  if (r.error) {
    console.error(`Could not run ${bin}: ${r.error.message}`);
    return 1;
  }
  return r.status === null ? 1 : r.status;
}

async function main(argv) {
  const [cmd, ...rest] = argv;
  const platform = process.platform;
  const binDir = defaultBinDir(platform, env, os.homedir());
  const installed = path.join(binDir, binaryName(platform));

  if (!cmd || cmd === '-h' || cmd === '--help') {
    process.stdout.write(HELP);
    return 0;
  }
  if (cmd === 'install') {
    const unknown = rest.filter((a) => a !== '--binary-only' && a !== '--no-restart');
    if (unknown.length) {
      console.error(`Unknown option: ${unknown[0]}\n\n${HELP}`);
      return 2;
    }
    const bin = await installBinary({ platform, arch: process.arch, env, binDir, version: pkg.version, log: console.log });
    const binaryOnly = rest.includes('--binary-only');
    const pathResult = binaryOnly ? null : ensureOnPath({ platform, vars: env, binDir });
    if (binaryOnly) return 0;
    const status = runSetup(bin, run, console.log, { restart: !rest.includes('--no-restart') });
    if (status === 0) printNextSteps(console.log, pathResult, binDir);
    return status;
  }
  if (!fs.existsSync(installed)) {
    console.error(`elivagar-agy is not installed yet (looked for ${installed}).\nRun: npx -y elivagar-agy@latest install`);
    return 1;
  }
  return run(installed, argv);
}

main(process.argv.slice(2)).then(
  (code) => process.exit(code),
  (err) => {
    console.error(`Error: ${err.message}`);
    process.exit(1);
  },
);
