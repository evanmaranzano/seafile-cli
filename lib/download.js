'use strict';

const http = require('node:http');
const https = require('node:https');
const net = require('node:net');
const path = require('node:path');
const tls = require('node:tls');

const RELEASES = 'https://github.com/evanmaranzano/seafile-cli/releases';
const DOWNLOAD_TIMEOUT_MS = 300000;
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
    'If this machine reaches the internet through a proxy, set HTTPS_PROXY (and NO_PROXY for hosts that must connect directly).',
    `If the download keeps failing, get the release archive by hand from ${RELEASES} and point SEAFILE_CLI_BIN at the extracted seafile-cli binary.`,
    'To download through a mirror, set SEAFILE_CLI_DOWNLOAD_BASE to the directory holding the assets.',
    `URL attempted: ${url}`,
  ];
}

function timeoutHint(timeoutMs) {
  return `timed out after ${timeoutMs / 1000}s; check the network, set HTTPS_PROXY if this machine uses a proxy, or set SEAFILE_CLI_DOWNLOAD_BASE to a reachable mirror`;
}

// Do not echo credentials embedded in a proxy URL.
function redactProxy(value) {
  return String(value).replace(/\/\/[^/@]*@/, '//***@');
}

function envValue(env, names) {
  for (const name of names) {
    const value = env[name];
    if (typeof value === 'string' && value.trim()) return value.trim();
  }
  return null;
}

function normalizedHost(hostname) {
  return String(hostname || '').replace(/^\[/, '').replace(/\]$/, '').toLowerCase();
}

function targetPort(target) {
  if (target.port) return Number(target.port);
  return target.protocol === 'https:' ? 443 : 80;
}

// no_proxy entries are separated by commas. Besides "*", an entry matches the
// exact host, a domain suffix (example.com, .example.com, *.example.com) or a
// host:port pair (example.com:8443, [::1]:8443).
function noProxyMatches(target, env = process.env) {
  const raw = envValue(env, ['NO_PROXY', 'no_proxy']);
  if (!raw) return false;
  const hostname = normalizedHost(target.hostname);
  const port = targetPort(target);

  for (const rawEntry of raw.split(',')) {
    const entry = rawEntry.trim().toLowerCase();
    if (!entry) continue;
    if (entry === '*') return true;

    let host = entry;
    let entryPort = null;
    const ipv6 = entry.match(/^\[([^\]]+)\](?::(\d+))?$/);
    if (ipv6) {
      host = ipv6[1];
      if (ipv6[2]) entryPort = Number(ipv6[2]);
    } else {
      const hostPort = entry.match(/^([^:]+):(\d+)$/);
      if (hostPort) {
        host = hostPort[1];
        entryPort = Number(hostPort[2]);
      }
    }
    if (entryPort !== null && entryPort !== port) continue;

    if (hostname === host) return true;
    if (host.startsWith('*.')) {
      // "*.example.com" covers subdomains but not the apex.
      const suffix = host.slice(1);
      if (hostname.endsWith(suffix) && hostname.length > suffix.length) return true;
      continue;
    }
    if (host.startsWith('.')) {
      // ".example.com" covers both the apex and every subdomain.
      if (hostname.endsWith(host) || hostname === host.slice(1)) return true;
      continue;
    }
    if (hostname.endsWith(`.${host}`)) return true;
  }
  return false;
}

function parseProxyUrl(value) {
  const raw = String(value || '').trim();
  if (!raw) return null;
  // Be forgiving about proxy URLs written without a scheme, as curl is.
  const text = /^[a-z][a-z0-9+.-]*:\/\//i.test(raw) ? raw : `http://${raw}`;
  let url;
  try {
    url = new URL(text);
  } catch {
    throw new InstallError(`invalid proxy URL: ${redactProxy(raw)}`, [
      'Use a URL such as http://user:secret@proxy.example.com:8080.',
    ]);
  }
  if (url.protocol !== 'http:') {
    throw new InstallError(`unsupported proxy URL scheme "${url.protocol}": only http:// proxies are supported`, [
      `Proxy URL: ${redactProxy(raw)}`,
      'Point HTTPS_PROXY/HTTP_PROXY at the HTTP CONNECT endpoint of the proxy.',
    ]);
  }

  let auth = null;
  if (url.username || url.password) {
    let user;
    let pass;
    try {
      user = decodeURIComponent(url.username);
      pass = decodeURIComponent(url.password);
    } catch {
      throw new InstallError(`invalid percent-encoding in proxy URL: ${redactProxy(raw)}`, [
        'Percent-encode special characters in the proxy user name and password.',
      ]);
    }
    auth = `Basic ${Buffer.from(`${user}:${pass}`).toString('base64')}`;
  }

  return {
    host: normalizedHost(url.hostname),
    port: url.port ? Number(url.port) : 80,
    // url.host keeps a non-default port but never the credentials.
    label: url.host,
    auth,
  };
}

function proxyFor(target, env = process.env) {
  if (noProxyMatches(target, env)) return null;
  const names =
    target.protocol === 'https:'
      ? ['HTTPS_PROXY', 'https_proxy', 'ALL_PROXY', 'all_proxy']
      : ['HTTP_PROXY', 'http_proxy', 'ALL_PROXY', 'all_proxy'];
  const value = envValue(env, names);
  return value ? parseProxyUrl(value) : null;
}

// https.Agent does not accept a pre-established TLS socket through a plain
// option, so hand it over via createConnection. The agent is single-use: each
// request (and each redirect) opens its own tunnel.
class TunnelAgent extends https.Agent {
  constructor(socket) {
    super({ keepAlive: false });
    this.tunnelSocket = socket;
  }

  createConnection(options, callback) {
    const socket = this.tunnelSocket;
    this.tunnelSocket = null;
    if (typeof callback === 'function') process.nextTick(callback, null, socket);
    return socket;
  }
}

function authorityFor(target) {
  const hostname = target.hostname;
  const host = hostname.includes(':') && !hostname.startsWith('[') ? `[${hostname}]` : hostname;
  return `${host}:${target.protocol === 'https:' ? target.port || 443 : target.port || 80}`;
}

function openTunnel(proxy, target, timeoutMs) {
  const authority = authorityFor(target);
  const proxyLabel = proxy.label;
  return new Promise((resolve, reject) => {
    let settled = false;
    const fail = (error) => {
      if (settled) return;
      settled = true;
      request.destroy();
      reject(error);
    };
    const headers = { host: authority };
    if (proxy.auth) headers['proxy-authorization'] = proxy.auth;

    const request = http.request({
      host: proxy.host,
      port: proxy.port,
      method: 'CONNECT',
      path: authority,
      headers,
      agent: false,
    });

    const timer = setTimeout(() => {
      fail(
        new InstallError(`timed out after ${timeoutMs / 1000}s connecting to proxy ${proxyLabel} for ${authority}`, [
          timeoutHint(timeoutMs),
          `Proxy currently used: ${proxyLabel}`,
        ]),
      );
    }, timeoutMs);
    timer.unref?.();

    request.once('connect', (response, socket, head) => {
      clearTimeout(timer);
      if (settled) {
        socket.destroy();
        return;
      }
      if (response.statusCode !== 200) {
        settled = true;
        socket.destroy();
        const needsAuth = response.statusCode === 407;
        reject(
          new InstallError(`proxy ${proxyLabel} refused CONNECT to ${authority}: HTTP ${response.statusCode}`, [
            needsAuth
              ? 'The proxy requires authentication: put user:pass in HTTPS_PROXY.'
              : 'The proxy blocked this destination; check its allowlist or set HTTPS_PROXY to another proxy.',
            `Proxy currently used: ${proxyLabel}`,
          ]),
        );
        return;
      }
      if (head && head.length) socket.unshift(head);
      settled = true;
      resolve(socket);
    });

    request.on('error', (err) => {
      clearTimeout(timer);
      fail(
        new InstallError(`could not reach proxy ${proxyLabel} for ${authority}: ${err.code || err.message}`, [
          'Check that the proxy is running and that HTTPS_PROXY points at its host and port.',
          `Proxy currently used: ${proxyLabel}`,
        ]),
      );
    });

    request.end();
  });
}

function startTls(socket, target, tlsOptions, proxy, timeoutMs) {
  return new Promise((resolve, reject) => {
    let settled = false;
    const options = { ...tlsOptions, socket };
    // An IP address is not a valid SNI name; the certificate is then checked
    // against its IP subjectAltName instead.
    if (target.hostname && !net.isIP(normalizedHost(target.hostname))) {
      options.servername = target.hostname;
    }
    const tlsSocket = tls.connect(options);
    const timer = setTimeout(() => {
      if (settled) return;
      settled = true;
      tlsSocket.destroy();
      reject(
        new InstallError(`timed out after ${timeoutMs / 1000}s establishing TLS with ${target.host} through proxy ${proxy.label}`, [
          timeoutHint(timeoutMs),
        ]),
      );
    }, timeoutMs);
    timer.unref?.();

    tlsSocket.once('secureConnect', () => {
      clearTimeout(timer);
      if (settled) return;
      settled = true;
      resolve(tlsSocket);
    });
    tlsSocket.once('error', (err) => {
      clearTimeout(timer);
      if (settled) return;
      settled = true;
      tlsSocket.destroy();
      reject(
        new InstallError(`TLS handshake with ${target.host} through proxy ${proxy.label} failed: ${err.message}`, [
          `Proxy currently used: ${proxy.label}`,
        ]),
      );
    });
  });
}

// One request, including the proxy route. Returns { redirect } for 3xx or
// { body } for a complete 200 response.
async function requestOnce(url, options = {}) {
  const env = options.env || process.env;
  const timeoutMs = options.timeoutMs || DOWNLOAD_TIMEOUT_MS;
  const tlsOptions = options.tls || {};

  let target;
  try {
    target = new URL(url);
  } catch {
    throw new InstallError(`invalid download URL: ${url}`, downloadHints(url));
  }
  const client = target.protocol === 'https:' ? https : target.protocol === 'http:' ? http : null;
  if (!client) {
    throw new InstallError(`unsupported download URL: ${url}`, downloadHints(url));
  }

  const proxy = proxyFor(target, env);
  const headers = { 'user-agent': 'seafile-cli-npm', accept: '*/*' };
  let requestTarget = target;
  let requestOptions;

  if (proxy && target.protocol === 'https:') {
    const tunnel = await openTunnel(proxy, target, timeoutMs);
    let tlsSocket;
    try {
      tlsSocket = await startTls(tunnel, target, tlsOptions, proxy, timeoutMs);
    } catch (err) {
      tunnel.destroy();
      throw err;
    }
    // https.request reuses the socket that already carries TLS; the agent must
    // not open another connection or perform TLS itself.
    requestOptions = { agent: new TunnelAgent(tlsSocket), headers };
  } else if (proxy) {
    // Plain-http targets use the proxy's absolute-URI form.
    requestTarget = null;
    const proxyHeaders = { ...headers, host: target.host };
    if (proxy.auth) proxyHeaders['proxy-authorization'] = proxy.auth;
    requestOptions = {
      agent: false,
      protocol: 'http:',
      hostname: proxy.host,
      port: proxy.port,
      method: 'GET',
      path: target.toString(),
      headers: proxyHeaders,
    };
  } else {
    requestOptions = { agent: false, headers, ...tlsOptions };
  }

  return new Promise((resolve, reject) => {
    const via = proxy ? ` through proxy ${proxy.label}` : '';
    const fail = (err) =>
      reject(
        new InstallError(`could not download ${url}${via}: ${err.message}`, [
          ...downloadHints(url),
          ...(proxy ? [`Proxy currently used: ${proxy.label}`] : []),
        ]),
      );

    const onResponse = (response) => {
      const status = response.statusCode || 0;
      if (status >= 300 && status < 400 && response.headers.location) {
        response.resume();
        resolve({ redirect: new URL(response.headers.location, target).toString() });
        return;
      }
      if (status !== 200) {
        response.resume();
        reject(
          new InstallError(
            `could not download ${url}${via}: HTTP ${status} ${response.statusMessage || ''}`.trim(),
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
      response.on('end', () => resolve({ body: Buffer.concat(chunks, size) }));
      response.on('error', (err) => fail(err));
    };

    const request = requestTarget
      ? client.request(requestTarget, requestOptions, onResponse)
      : client.request(requestOptions, onResponse);

    request.setTimeout(timeoutMs, () => {
      request.destroy(new Error(timeoutHint(timeoutMs)));
    });
    request.on('error', (err) => fail(err));
    request.end();
  });
}

async function fetchBuffer(url, options = {}) {
  let current = url;
  let redirectsLeft = options.maxRedirects === undefined ? MAX_REDIRECTS : options.maxRedirects;
  for (;;) {
    const result = await requestOnce(current, options);
    if (!result.redirect) return result.body;
    if (redirectsLeft <= 0) {
      throw new InstallError(`too many redirects downloading ${url}`, downloadHints(url));
    }
    redirectsLeft -= 1;
    current = result.redirect;
  }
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
  parseProxyUrl,
  noProxyMatches,
  proxyFor,
  DOWNLOAD_TIMEOUT_MS,
  RELEASES,
};
