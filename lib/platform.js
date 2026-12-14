'use strict';

// Release assets are named seafile-cli_<version>_<os>_<arch>.zip (windows) or
// .tar.gz (linux, darwin), where os and arch are the Go names, not Node's.

const OS_BY_PLATFORM = {
  win32: 'windows',
  linux: 'linux',
  darwin: 'darwin',
};

const ARCH_BY_ARCH = {
  x64: 'amd64',
  arm64: 'arm64',
};

function resolveTarget(platform = process.platform, arch = process.arch) {
  const os = OS_BY_PLATFORM[platform];
  if (!os) {
    throw new Error(
      `unsupported platform "${platform}": seafile-cli ships for windows, linux and darwin`,
    );
  }
  const cpu = ARCH_BY_ARCH[arch];
  if (!cpu) {
    throw new Error(
      `unsupported architecture "${arch}": seafile-cli ships for amd64 and arm64`,
    );
  }
  return { os, arch: cpu };
}

function assetName(version, target) {
  const ext = target.os === 'windows' ? 'zip' : 'tar.gz';
  return `seafile-cli_${version}_${target.os}_${target.arch}.${ext}`;
}

function binaryName(os) {
  return os === 'windows' ? 'seafile-cli.exe' : 'seafile-cli';
}

module.exports = { resolveTarget, assetName, binaryName };
