'use strict';

const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawnSync } = require('node:child_process');

const { InstallError, releaseBaseUrl, fetchBuffer, checksumFor } = require('./download');
const { assetName, binaryName, resolveTarget } = require('./platform');

function cacheRoot(env = process.env) {
  const override = env.SEAFILE_CLI_CACHE;
  if (override && override.trim()) return path.resolve(override.trim());
  if (process.platform === 'win32') {
    const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
    return path.join(local, 'seafile-cli');
  }
  return path.join(os.homedir(), '.cache', 'seafile-cli');
}

function cacheBinaryPath(version, target, env = process.env) {
  // Platform and arch are part of the path so a cache shared across machines
  // (a network home dir, several containers) cannot hand out a foreign binary.
  return path.join(cacheRoot(env), `${target.os}-${target.arch}`, `v${version}`, binaryName(target.os));
}

function isCachedBinary(file) {
  try {
    return fs.statSync(file).isFile() && fs.statSync(file).size > 0;
  } catch {
    return false;
  }
}

function sha256File(file) {
  return crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
}

function tarCommand() {
  // Git for Windows ships GNU tar, which cannot read zip archives and reads a
  // drive-letter path as a remote host. Windows also ships bsdtar in System32;
  // prefer it so a real release .zip extracts from any shell.
  if (process.platform !== 'win32') return 'tar';
  const systemTar = path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'tar.exe');
  return fs.existsSync(systemTar) ? systemTar : 'tar';
}

function extractArchive(archivePath, destDir, target) {
  // Run tar from the archive's directory with host-relative arguments: GNU
  // tar (shipped with Git for Windows) reads a drive-letter path such as
  // C:\... as a remote "host:path" archive and fails to open it.
  const cwd = path.dirname(archivePath);
  const archiveName = path.basename(archivePath);
  let dest = path.relative(cwd, destDir);
  if (!dest) dest = '.';
  const args =
    target.os === 'windows'
      ? ['-xf', archiveName, '-C', dest]
      : ['-xzf', archiveName, '-C', dest];
  const result = spawnSync(tarCommand(), args, {
    cwd,
    stdio: ['ignore', 'ignore', 'pipe'],
    encoding: 'utf8',
  });
  if (result.error) {
    throw new InstallError(`could not run tar: ${result.error.message}`, [
      'tar ships with Windows 10+ and every supported linux and macOS version.',
      'If tar is missing, extract the release archive by hand and point SEAFILE_CLI_BIN at the binary.',
    ]);
  }
  if (result.status !== 0) {
    const detail = (result.stderr || '').trim() || `tar exited with code ${result.status}`;
    throw new InstallError(`could not extract ${path.basename(archivePath)}: ${detail}`, [
      'The downloaded archive looks broken; delete it by re-running, or download it by hand from the release page.',
    ]);
  }
}

function findBinary(dir, name) {
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      const nested = findBinary(full, name);
      if (nested) return nested;
    } else if (entry.isFile() && entry.name === name) {
      return full;
    }
  }
  return null;
}

function moveIntoPlace(from, to) {
  // Another first run may have finished while this one was downloading.
  if (isCachedBinary(to)) {
    fs.rmSync(from, { force: true });
    return;
  }
  try {
    fs.renameSync(from, to);
  } catch (err) {
    if ((err.code === 'EEXIST' || err.code === 'EPERM') && isCachedBinary(to)) {
      fs.rmSync(from, { force: true });
      return;
    }
    throw new InstallError(`could not move the binary into ${to}: ${err.message}`, [
      'Delete the cache directory and re-run; if it keeps failing, check file permissions and antivirus.',
    ]);
  }
}

async function ensureBinary({ version, env = process.env, target = resolveTarget(), log = () => {} } = {}) {
  const cached = cacheBinaryPath(version, target, env);
  if (isCachedBinary(cached)) return cached;

  const base = releaseBaseUrl(version, env);
  const asset = assetName(version, target);
  const root = cacheRoot(env);
  fs.mkdirSync(root, { recursive: true });
  const workDir = fs.mkdtempSync(path.join(root, '.tmp-'));

  try {
    const archivePath = path.join(workDir, asset);
    log(`seafile-cli: downloading ${asset}`);
    const archive = await fetchBuffer(base + asset, { env });
    fs.writeFileSync(archivePath, archive);

    const checksums = (await fetchBuffer(base + 'checksums.txt', { env })).toString('utf8');
    const expected = checksumFor(checksums, asset);
    if (!expected) {
      throw new InstallError(`checksums.txt does not list ${asset}`, [
        `The v${version} release should list ${asset} in checksums.txt.`,
        'Try again in a moment; if it persists, report the release as broken.',
      ]);
    }
    const actual = sha256File(archivePath);
    if (actual !== expected) {
      fs.rmSync(archivePath, { force: true });
      throw new InstallError(`checksum mismatch for ${asset}: expected ${expected}, got ${actual}`, [
        'The downloaded archive was corrupt or tampered with; it has been deleted and nothing was cached.',
        'Re-run the command to download it again, or get the archive by hand from the release page.',
      ]);
    }

    extractArchive(archivePath, workDir, target);
    const extracted = findBinary(workDir, binaryName(target.os));
    if (!extracted) {
      throw new InstallError(`${asset} does not contain ${binaryName(target.os)}`, [
        'The release archive looks wrong; download it by hand from the release page to inspect it.',
      ]);
    }
    if (target.os !== 'windows') fs.chmodSync(extracted, 0o755);

    fs.mkdirSync(path.dirname(cached), { recursive: true });
    moveIntoPlace(extracted, cached);
    log(`seafile-cli: installed ${cached}`);
    return cached;
  } finally {
    fs.rmSync(workDir, { recursive: true, force: true });
  }
}

module.exports = {
  ensureBinary,
  cacheRoot,
  cacheBinaryPath,
  checksumFor,
  extractArchive,
  findBinary,
};
