'use strict';

const http = require('node:http');
const https = require('node:https');
const path = require('node:path');

const RELEASES = 'https://github.com/evanmaranzano/seafile-cli/releases';
const DOWNLOAD_TIMEOUT_MS = 180000;
const MAX_REDIRECTS = 5;

class InstallError extends Error {
  constructor(message, hints = []) {
    super(message);
    this.name = 'InstallError';
    this.hints = hints;
  }
}

function releaseBaseUrl(version, env = process.env) {
  const override = env.SEAFILE_CLI_DOWNLOAD_BASE;
  const base = override && override.trim() ? override.trim() : `${RELEASES}/download/v${version}/`;
  return base.endsWith('/') ? base : `${base}/`;
}

function downloadHints(url) {
  return [
    'Check that this machine can reach github.com.',
    `If the download keeps failing, get the release archive by hand from ${RELEASES} and point SEAFILE_CLI_BIN at the extracted seafile-cli binary.`,
    'To download through a mirror, set SEAFILE_CLI_DOWNLOAD_BASE to the directory holding the assets.',
    `URL attempted: ${url}`,
  ];
}

// Plain http/https rather than fetch: the wrapper exits right after an error,
// and undici's keep-alive/async handles make process.exit() race on Windows.
function fetchBuffer(url, redirectsLeft = MAX_REDIRECTS) {
  return new Promise((resolve, reject) => {
    let target;
    try {
      target = new URL(url);
    } catch {
      reject(new InstallError(`invalid download URL: ${url}`, downloadHints(url)));
      return;
    }
    const client = target.protocol === 'https:' ? https : target.protocol === 'http:' ? http : null;
    if (!client) {
      reject(new InstallError(`unsupported download URL: ${url}`, downloadHints(url)));
      return;
    }

    const request = client.get(
      target,
      { agent: false, headers: { 'user-agent': 'seafile-cli-npm', accept: '*/*' } },
      (response) => {
        const status = response.statusCode || 0;
        if (status >= 300 && status < 400 && response.headers.location) {
          response.resume();
          if (redirectsLeft <= 0) {
            reject(new InstallError(`too many redirects downloading ${url}`, downloadHints(url)));
            return;
          }
          const next = new URL(response.headers.location, target).toString();
          resolve(fetchBuffer(next, redirectsLeft - 1));
          return;
        }
        if (status !== 200) {
          response.resume();
          reject(
            new InstallError(
              `could not download ${url}: HTTP ${status} ${response.statusMessage || ''}`.trim(),
              downloadHints(url),
            ),
          );
          return;
        }
        const chunks = [];
        let size = 0;
        response.on('data', (chunk) => {
          chunks.push(chunk);
          size += chunk.length;
        });
        response.on('end', () => resolve(Buffer.concat(chunks, size)));
        response.on('error', (err) => {
          reject(new InstallError(`could not download ${url}: ${err.message}`, downloadHints(url)));
        });
      },
    );
    request.setTimeout(DOWNLOAD_TIMEOUT_MS, () => {
      request.destroy(new Error(`timed out after ${DOWNLOAD_TIMEOUT_MS / 1000}s`));
    });
    request.on('error', (err) => {
      reject(new InstallError(`could not download ${url}: ${err.message}`, downloadHints(url)));
    });
  });
}

// checksums.txt is "<sha256>  <filename>" per line, the coreutils sha256sum format.
function checksumFor(checksumsText, filename) {
  for (const line of checksumsText.split(/\r?\n/)) {
    const match = line.trim().match(/^([a-fA-F0-9]{64})\s+\*?(.+)$/);
    if (!match) continue;
    const listed = match[2].trim().replace(/\\/g, '/');
    if (listed === filename || path.posix.basename(listed) === filename) {
      return match[1].toLowerCase();
    }
  }
  return null;
}

module.exports = {
  InstallError,
  releaseBaseUrl,
  fetchBuffer,
  checksumFor,
  downloadHints,
  RELEASES,
};
