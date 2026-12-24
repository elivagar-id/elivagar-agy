'use strict';
const path = require('node:path');

// Release asset for this machine; names match .github/workflows/release.yml.
function assetName(platform, arch) {
  const os = { linux: 'linux', darwin: 'darwin', win32: 'windows' }[platform];
  const cpu = { x64: 'amd64', arm64: 'arm64' }[arch];
  if (!os || !cpu) throw new Error(`Unsupported platform: ${platform}/${arch}`);
  if (os === 'windows' && cpu !== 'amd64') {
    throw new Error('No Windows arm64 build is published yet; build from source (see the repository README).');
  }
  return `elivagar-agy-${os}-${cpu}${os === 'windows' ? '.exe' : ''}`;
}

function binaryName(platform) {
  return platform === 'win32' ? 'elivagar-agy.exe' : 'elivagar-agy';
}

// Same locations as get.sh / get.ps1, so an npx install and a script install
// replace each other instead of living side by side.
function defaultBinDir(platform, env, home) {
  if (env.ELIVAGAR_AGY_BIN_DIR) return env.ELIVAGAR_AGY_BIN_DIR;
  if (platform === 'win32') {
    return path.join(env.LOCALAPPDATA || path.join(home, 'AppData', 'Local'), 'elivagar-agy', 'bin');
  }
  return path.join(home, '.local', 'bin');
}

module.exports = { assetName, binaryName, defaultBinDir };
