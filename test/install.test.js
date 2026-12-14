'use strict';

const { test, after } = require('node:test');
const assert = require('node:assert/strict');
const { spawn, spawnSync } = require('node:child_process');
const crypto = require('node:crypto');
const fs = require('node:fs');
const http = require('node:http');
const os = require('node:os');
const path = require('node:path');

const { assetName, binaryName, resolveTarget } = require('../lib/platform');
const { cacheBinaryPath, cacheRoot, checksumFor, ensureBinary } = require('../lib/install');
const pkg = require('../package.json');

const CLI = path.join(__dirname, '..', 'bin', 'seafile-cli.js');
const target = resolveTarget();
const VERSION = pkg.version;
const ASSET = assetName(VERSION, target);

const tempDirs = [];
function tempDir(prefix) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), `seafile-cli-${prefix}-`));
  tempDirs.push(dir);
  return dir;
}

after(() => {
  for (const dir of tempDirs) fs.rmSync(dir, { recursive: true, force: true });
});

function cleanEnv() {
  const env = { ...process.env };
  delete env.SEAFILE_CLI_BIN;
  delete env.SEAFILE_CLI_CACHE;
  delete env.SEAFILE_CLI_DOWNLOAD_BASE;
  return env;
}

function runCli(args, extraEnv = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [CLI, ...args], {
      env: { ...cleanEnv(), ...extraEnv },
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    let stdout = '';
    let stderr = '';
    child.stdout.on('data', (chunk) => { stdout += chunk; });
    child.stderr.on('data', (chunk) => { stderr += chunk; });
    child.on('error', reject);
    child.on('close', (code, signal) => resolve({ code, signal, stdout, stderr }));
  });
}

// A tiny real binary (not a placeholder file) so the extracted-run tests can
// execute what they download.
function stageFixtureBinary() {
  const dir = tempDir('stage');
  const file = path.join(dir, binaryName(target.os));
  if (target.os === 'windows') {
    const where = path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'where.exe');
    assert.ok(fs.existsSync(where), `fixture binary missing: ${where}`);
    fs.copyFileSync(where, file);
  } else {
    fs.writeFileSync(file, `#!/bin/sh\nexec "${process.execPath}" "$@"\n`);
    fs.chmodSync(file, 0o755);
  }
  return file;
}

function tarCommand() {
  // Mirror lib/install.js: System32 bsdtar writes and reads real zip files.
  if (process.platform !== 'win32') return 'tar';
  const systemTar = path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'tar.exe');
  return fs.existsSync(systemTar) ? systemTar : 'tar';
}

function buildArchive(version = VERSION) {
  const dir = tempDir('assets');
  const stage = tempDir('archive');
  const binary = stageFixtureBinary();
  fs.mkdirSync(path.join(stage, 'nested'), { recursive: true });
  fs.renameSync(binary, path.join(stage, 'nested', path.basename(binary)));
  // Run tar from the output directory with host-relative arguments: GNU tar
  // (shipped with Git for Windows) reads a drive-letter path such as C:\... as
  // a remote "host:path" archive and fails to open it.
  const name = assetName(version, target);
  const args = target.os === 'windows' ? ['-a', '-cf', name] : ['-czf', name];
  let stageArg = path.relative(dir, stage);
  if (!stageArg) stageArg = '.';
  args.push('-C', stageArg, 'nested');
  const result = spawnSync(tarCommand(), args, { cwd: dir, encoding: 'utf8' });
  assert.equal(result.status, 0, `tar failed: ${result.stderr || result.error}`);
  const archive = path.join(dir, name);
  if (target.os === 'windows') {
    const magic = fs.readFileSync(archive).subarray(0, 2).toString('latin1');
    assert.equal(magic, 'PK', 'the windows release asset must be a real zip');
  }
  return archive;
}

function sha256(buffer) {
  return crypto.createHash('sha256').update(buffer).digest('hex');
}

async function startAssetServer(archive) {
  const archiveBody = fs.readFileSync(archive);
  const requests = [];
  const server = http.createServer((req, res) => {
    const name = path.posix.basename(req.url.split('?')[0]);
    requests.push(name);
    if (name === ASSET) {
      res.writeHead(200, { 'content-type': 'application/octet-stream' });
      res.end(archiveBody);
      return;
    }
    if (name === 'checksums.txt') {
      res.writeHead(200, { 'content-type': 'text/plain' });
      res.end(`${sha256(archiveBody)}  ${ASSET}\n`);
      return;
    }
    res.writeHead(404, { 'content-type': 'text/plain' });
    res.end('not found');
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();
  return {
    base: `http://127.0.0.1:${port}/releases/download/v${VERSION}/`,
    requests,
    close: () => new Promise((resolve) => server.close(resolve)),
  };
}

test('maps node platform and arch onto release asset names', () => {
  const combos = [
    ['win32', 'x64', 'windows', 'amd64', 'seafile-cli_0.1.0_windows_amd64.zip'],
    ['win32', 'arm64', 'windows', 'arm64', 'seafile-cli_0.1.0_windows_arm64.zip'],
    ['linux', 'x64', 'linux', 'amd64', 'seafile-cli_0.1.0_linux_amd64.tar.gz'],
    ['linux', 'arm64', 'linux', 'arm64', 'seafile-cli_0.1.0_linux_arm64.tar.gz'],
    ['darwin', 'x64', 'darwin', 'amd64', 'seafile-cli_0.1.0_darwin_amd64.tar.gz'],
    ['darwin', 'arm64', 'darwin', 'arm64', 'seafile-cli_0.1.0_darwin_arm64.tar.gz'],
  ];
  for (const [platform, arch, os, cpu, asset] of combos) {
    const resolved = resolveTarget(platform, arch);
    assert.deepEqual(resolved, { os, arch: cpu });
    assert.equal(assetName('0.1.0', resolved), asset);
  }
  assert.equal(binaryName('windows'), 'seafile-cli.exe');
  assert.equal(binaryName('linux'), 'seafile-cli');
  assert.throws(() => resolveTarget('freebsd', 'x64'), /unsupported platform/);
  assert.throws(() => resolveTarget('linux', 'ia32'), /unsupported architecture/);
});

test('reads checksums.txt in sha256sum format', () => {
  const hash = 'a'.repeat(64);
  assert.equal(checksumFor(`${hash}  seafile-cli_0.1.0_linux_amd64.tar.gz\n`, 'seafile-cli_0.1.0_linux_amd64.tar.gz'), hash);
  assert.equal(checksumFor(`${hash} *seafile-cli_0.1.0_linux_amd64.tar.gz\n`, 'seafile-cli_0.1.0_linux_amd64.tar.gz'), hash);
  assert.equal(checksumFor(`${hash}  dist/seafile-cli_0.1.0_linux_amd64.tar.gz\n`, 'seafile-cli_0.1.0_linux_amd64.tar.gz'), hash);
  assert.equal(checksumFor(`${hash}  other.zip\n`, 'seafile-cli_0.1.0_linux_amd64.tar.gz'), null);
  assert.equal(checksumFor('not a checksum line\n', 'seafile-cli_0.1.0_linux_amd64.tar.gz'), null);
});

test('downloads, verifies and caches the binary for this platform', async () => {
  const archive = buildArchive();
  const server = await startAssetServer(archive);
  const cache = tempDir('cache');
  const env = { ...cleanEnv(), SEAFILE_CLI_CACHE: cache, SEAFILE_CLI_DOWNLOAD_BASE: server.base };
  try {
    const binary = await ensureBinary({ version: VERSION, env });
    assert.equal(binary, cacheBinaryPath(VERSION, target, env));
    assert.ok(fs.existsSync(binary), 'cached binary should exist');
    assert.ok(fs.statSync(binary).size > 0);
    assert.deepEqual(server.requests, [ASSET, 'checksums.txt']);
    if (target.os !== 'windows') {
      assert.equal(fs.statSync(binary).mode & 0o777, 0o755);
    }
    const leftovers = fs.readdirSync(cacheRoot(env)).filter((name) => name.startsWith('.tmp-'));
    assert.deepEqual(leftovers, [], 'no temp dirs should be left behind');
    assert.equal(path.relative(cacheRoot(env), binary), path.join(`${target.os}-${target.arch}`, `v${VERSION}`, binaryName(target.os)));
  } finally {
    await server.close();
  }
});

test('a cached binary is reused without touching the network', async () => {
  const archive = buildArchive();
  const server = await startAssetServer(archive);
  const cache = tempDir('cache');
  const env = { ...cleanEnv(), SEAFILE_CLI_CACHE: cache, SEAFILE_CLI_DOWNLOAD_BASE: server.base };
  try {
    const first = await ensureBinary({ version: VERSION, env });
    assert.equal(server.requests.length, 2);
    const second = await ensureBinary({ version: VERSION, env });
    assert.equal(second, first);
    assert.equal(server.requests.length, 2, 'second run must not download');
  } finally {
    await server.close();
  }
});

test('a checksum mismatch deletes the download, caches nothing and exits 1', async () => {
  const archive = buildArchive();
  const body = fs.readFileSync(archive);
  const server = http.createServer((req, res) => {
    const name = path.posix.basename(req.url.split('?')[0]);
    if (name === ASSET) {
      res.writeHead(200);
      res.end(body);
      return;
    }
    if (name === 'checksums.txt') {
      res.writeHead(200, { 'content-type': 'text/plain' });
      res.end(`${'0'.repeat(64)}  ${ASSET}\n`);
      return;
    }
    res.writeHead(404);
    res.end();
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}/releases/download/v${VERSION}/`;
  const cache = tempDir('cache');
  try {
    const result = await runCli(['repo', 'list'], {
      SEAFILE_CLI_CACHE: cache,
      SEAFILE_CLI_DOWNLOAD_BASE: base,
    });
    assert.equal(result.code, 1, `stderr: ${result.stderr}`);
    assert.match(result.stderr, /checksum mismatch/);
    assert.match(result.stderr, /deleted|cached/i);
    assert.match(result.stderr, /deleted|cached/i);
    assert.ok(!fs.existsSync(cacheBinaryPath(VERSION, target, { SEAFILE_CLI_CACHE: cache })));
    const leftovers = fs.readdirSync(cache).filter((name) => name.startsWith('.tmp-'));
    assert.deepEqual(leftovers, []);
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});

test('SEAFILE_CLI_BIN runs the given binary, forwards argv and passes the exit code through', async () => {
  const probe = 'console.log(JSON.stringify(process.argv.slice(1))); process.exit(Number(process.env.PROBE_EXIT || 0));';
  const result = await runCli(['-e', probe, 'repo', 'list', '--json'], {
    SEAFILE_CLI_BIN: process.execPath,
    PROBE_EXIT: '37',
    SEAFILE_CLI_DOWNLOAD_BASE: 'http://127.0.0.1:1/',
  });
  assert.equal(result.code, 37);
  assert.deepEqual(JSON.parse(result.stdout), ['repo', 'list', '--json']);

  const version = await runCli(['--version'], {
    SEAFILE_CLI_BIN: process.execPath,
    SEAFILE_CLI_DOWNLOAD_BASE: 'http://127.0.0.1:1/',
  });
  assert.equal(version.code, 0);
  assert.equal(version.stdout.trim(), process.version);
});

test('a downloaded binary is extracted, executed and its exit code passed through', async () => {
  const archive = buildArchive();
  const server = await startAssetServer(archive);
  const cache = tempDir('cache');
  const env = { SEAFILE_CLI_CACHE: cache, SEAFILE_CLI_DOWNLOAD_BASE: server.base };
  try {
    const args = target.os === 'windows' ? ['node.exe'] : ['--version'];
    const ok = await runCli(args, env);
    assert.equal(ok.code, 0, `expected success, got ${ok.code}: ${ok.stderr}`);
    assert.match(ok.stdout.toLowerCase(), target.os === 'windows' ? /node\.exe/ : /v\d+\./);

    if (target.os === 'windows') {
      const missing = await runCli(['no-such-command-for-seafile-cli-tests'], env);
      assert.equal(missing.code, 1, 'exit code of the extracted binary must pass through');
    }
  } finally {
    await server.close();
  }
});

test('a failed download explains how to recover and exits 1', async () => {
  const server = http.createServer((req, res) => {
    res.writeHead(404, { 'content-type': 'text/plain' });
    res.end('not found');
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}/releases/download/v${VERSION}/`;
  const cache = tempDir('cache');
  try {
    const result = await runCli(['repo', 'list'], {
      SEAFILE_CLI_CACHE: cache,
      SEAFILE_CLI_DOWNLOAD_BASE: base,
    });
    assert.equal(result.code, 1);
    assert.match(result.stderr, /could not download/);
    assert.match(result.stderr, /HTTP 404/);
    assert.match(result.stderr, /github\.com/);
    assert.match(result.stderr, /SEAFILE_CLI_BIN/);
    assert.match(result.stderr, /SEAFILE_CLI_DOWNLOAD_BASE/);
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});

test('follows a redirect for the release asset', async () => {
  const archive = buildArchive();
  const body = fs.readFileSync(archive);
  const requests = [];
  const server = http.createServer((req, res) => {
    const url = req.url.split('?')[0];
    const name = path.posix.basename(url);
    requests.push(url);
    if (url.startsWith('/objects/')) {
      res.writeHead(200, { 'content-type': 'application/octet-stream' });
      res.end(body);
      return;
    }
    if (name === ASSET) {
      res.writeHead(302, { location: `/objects/${ASSET}` });
      res.end();
      return;
    }
    if (name === 'checksums.txt') {
      res.writeHead(200, { 'content-type': 'text/plain' });
      res.end(`${sha256(body)}  ${ASSET}\n`);
      return;
    }
    res.writeHead(404);
    res.end();
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}/releases/download/v${VERSION}/`;
  const cache = tempDir('cache');
  const env = { ...cleanEnv(), SEAFILE_CLI_CACHE: cache, SEAFILE_CLI_DOWNLOAD_BASE: base };
  try {
    const binary = await ensureBinary({ version: VERSION, env });
    assert.ok(fs.existsSync(binary));
    assert.equal(requests.filter((url) => url.startsWith('/objects/')).length, 1);
    assert.equal(requests.filter((url) => url.endsWith('checksums.txt')).length, 1);
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});

test('checksums.txt without this asset is a hard error', async () => {
  const archive = buildArchive();
  const body = fs.readFileSync(archive);
  const server = http.createServer((req, res) => {
    const name = path.posix.basename(req.url.split('?')[0]);
    if (name === ASSET) {
      res.writeHead(200);
      res.end(body);
      return;
    }
    if (name === 'checksums.txt') {
      res.writeHead(200, { 'content-type': 'text/plain' });
      res.end(`${sha256(body)}  some-other-asset.zip\n`);
      return;
    }
    res.writeHead(404);
    res.end();
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}/releases/download/v${VERSION}/`;
  const cache = tempDir('cache');
  try {
    const result = await runCli(['repo', 'list'], {
      SEAFILE_CLI_CACHE: cache,
      SEAFILE_CLI_DOWNLOAD_BASE: base,
    });
    assert.equal(result.code, 1, `stderr: ${result.stderr}`);
    assert.match(result.stderr, /does not list/);
    assert.ok(!fs.existsSync(cacheBinaryPath(VERSION, target, { SEAFILE_CLI_CACHE: cache })));
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});

test('cache root honours SEAFILE_CLI_CACHE and the per-version layout', () => {
  const override = path.join(os.tmpdir(), 'seafile-cli-cache-probe');
  assert.equal(cacheRoot({ SEAFILE_CLI_CACHE: override }), path.resolve(override));
  const defaultRoot = cacheRoot({});
  if (process.platform === 'win32') {
    assert.ok(defaultRoot.endsWith(path.join('seafile-cli')) && defaultRoot.includes('Local'));
  } else {
    assert.equal(defaultRoot, path.join(os.homedir(), '.cache', 'seafile-cli'));
  }
  assert.equal(
    cacheBinaryPath('1.2.3', target, { SEAFILE_CLI_CACHE: override }),
    path.join(path.resolve(override), `${target.os}-${target.arch}`, 'v1.2.3', binaryName(target.os)),
  );
});
