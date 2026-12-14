#!/usr/bin/env node
'use strict';

// npm entry point: fetch the platform binary for this version once, cache it,
// then hand every argument to it and pass its exit code through.

const path = require('node:path');
const { spawnSync } = require('node:child_process');

const pkg = require('../package.json');
const { InstallError } = require('../lib/download');
const { ensureBinary } = require('../lib/install');
const { resolveTarget } = require('../lib/platform');

function isScript(file) {
  return /\.(c|m)?js$/i.test(file);
}

function run(command, args) {
  const result = spawnSync(command, args, { stdio: 'inherit', env: process.env });
  if (result.error) {
    const detail = result.error.code === 'ENOENT'
      ? `${command} was not found or is not executable`
      : result.error.message;
    throw new InstallError(detail, [
      'If SEAFILE_CLI_BIN is set, point it at an existing seafile-cli binary.',
      'Delete the cached binary and re-run to download it again.',
    ]);
  }
  if (result.signal) {
    // Ctrl-C and friends: exit the way a signal-terminated shell command does.
    return 130;
  }
  return result.status === null ? 1 : result.status;
}

async function main() {
  const override = process.env.SEAFILE_CLI_BIN;
  let binary;
  if (override && override.trim()) {
    binary = path.resolve(override.trim());
  } else {
    binary = await ensureBinary({
      version: pkg.version,
      target: resolveTarget(),
      log: (line) => process.stderr.write(`${line}\n`),
    });
  }

  const args = process.argv.slice(2);
  // A .js binary (SEAFILE_CLI_BIN pointing at a script, e.g. in tests) is not
  // directly executable on Windows, so run it with the current node.
  if (isScript(binary)) return run(process.execPath, [binary, ...args]);
  return run(binary, args);
}

main().then(
  (code) => { process.exitCode = code; },
  (err) => {
    process.stderr.write(`seafile-cli: ${err && err.message ? err.message : err}\n`);
    if (err instanceof InstallError) {
      for (const hint of err.hints) process.stderr.write(`  ${hint}\n`);
    }
    process.exitCode = 1;
  },
);
