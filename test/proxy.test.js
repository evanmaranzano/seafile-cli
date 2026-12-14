'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const https = require('node:https');
const net = require('node:net');

const {
  InstallError,
  fetchBuffer,
  parseProxyUrl,
  noProxyMatches,
  proxyFor,
  DOWNLOAD_TIMEOUT_MS,
} = require('../lib/download');

// Test-only self-signed certificate for 127.0.0.1; it is never used outside
// these tests.
const KEY_PEM = "-----BEGIN PRIVATE KEY-----\r\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQCtOzMaWYHR4A1i\r\nAYJrcqXloF9CpLX4qNYL/z78z2//xesmLimqdYg12CZL4tOrGPc53M2GhLnSVKFB\r\nH4+Lv/bCNgcKeV7jijbC4hLeFWAvG5fVKDodJ1GGJjjw4iACvW+2VPtpnWTVL3mo\r\n9izZYP7H1dhPj3Ka/+DlidNNYjf1XMYN1qlSFzzF+3dGe4NaP8UZ9X1kY8+5i4fx\r\nyhVsBkOfmtrsWyEGQT6hp/owTb83AG1ci2K2M055dd0Ti2W6Q6X/nVbJob86CVLa\r\n5yPEPzwNgbTCR8dXLwsCCstq7cpOWqSUunVrncrUDdhKBE0pX4dLzq32ED/TN49v\r\nxXkMIbtHAgMBAAECggEAJIpYPTakK6EXMZUf7YpBdC5f6a7Us57ph55PqwQWm90j\r\nvOn/3/TqxnDRozA1deHORGZO9BELIVK4sQP3Q4M6ibzbv1naqiR9aJ5HXJEluMoZ\r\nPN0/ZObmS2XEnQsVtX5AEjXa0mxg2JcrEnja/P94vq5c8mtPwWI4DjMEX05Yf2i4\r\no5G8wRm8Rbbd2lErc8hpIv8TwdeyKrzghDc0u4OkSUOfeBB9FBFvg7nbYi4DtCi9\r\nUjh0N75xYFPduHT7Fds2Ad4mCyoN5ybMUiwJH8SP1bJ1OyB6AxLpeghotuRiXgzj\r\n654j0a87/aUuJQ5r17/cIM1T9ePfzh1pTA66nPsgAQKBgQDyhz5rUIpxV937QekT\r\nwYwwgCFVa6pX7ooBMLSyUaJNz5FGJ+Sw1bFCG1LjFGhHaaWuY6T48iYIIpCFKWEj\r\nZYyYpZCygPpMTTNKWIOQROp6sYHh8PRQpVFj09UYpHiw7o7UUUl3egs8RV6ychWp\r\nE/Np1yRU4Z6DpyhrGo5pauaK7wKBgQC22oz6GgW7cLlFLl4uUdCsr5pA1+t3v3fW\r\nJDMluClMF5g79Vox4hJKWuZKvOhSbbd1lYiqDvcuEN90IYW/woY9Z+X6CYqKT2pp\r\n0x+D3xPfsBrhYYRB42d+pP1Z5jcAcLLjXXowBV4nzOJ8LCTYtcxW7Mle8jmhLBxW\r\nhyP5fK41KQKBgF7W/FXC3SCNl8TVdWvAWC3vLRnWTHquUVE91quUuL9s2AZzOz7b\r\nkcGkJbmfFVg3vA6B8NVY+/5aZeFs2QuafmyC8h6byUVlOxVrn6cfDAKGv5+3NhMD\r\nUtySzdYhGwE1iK0GTJBoLVSYW/u0GTxRDPLqqs52nCInj+qyK9aVcyoJAoGAOUcS\r\nnBFktEdmMa6Jn/bO6BkFt8QrJVKbxj+Gqg0bGpPVgwqjGzcWxaXdt5GfMJrfufyC\r\nV8riUNLGPEl37Q6RIFEYcA9nD1Y7HjUdDSDmx84RTYJPfJgwRjKGjg+YMRIcZy5T\r\n5RD5YnxCgeUOEbg47w2zMoOr27nGkrA4a6FLrKkCgYEAhJRni6RPR3sDYvy9yqJx\r\nFlr0QzBlzoqUOD0I5zjg8E61H1cFCx9i/oh7ugxuwkYh+8tWFsBfwKP+k/POwwV4\r\nVHxPHlmfNq9DyDqZZHqtI08Jl3CFGxrm+Re9DwWkd+2w7bl7nZp7P4rQ06Ve8yY1\r\nxaOxeu6Es2Ugn7UgIo0W4yA=\r\n-----END PRIVATE KEY-----\r\n";
const CERT_PEM = "-----BEGIN CERTIFICATE-----\r\nMIIDJTCCAg2gAwIBAgIUeCeymuUHaWAEi0UPgOHAVEVvCjEwDQYJKoZIhvcNAQEL\r\nBQAwFDESMBAGA1UEAwwJMTI3LjAuMC4xMB4XDTI2MTIxNDA4NTIwOVoXDTM2MTIx\r\nMTA4NTIwOVowFDESMBAGA1UEAwwJMTI3LjAuMC4xMIIBIjANBgkqhkiG9w0BAQEF\r\nAAOCAQ8AMIIBCgKCAQEArTszGlmB0eANYgGCa3Kl5aBfQqS1+KjWC/8+/M9v/8Xr\r\nJi4pqnWINdgmS+LTqxj3OdzNhoS50lShQR+Pi7/2wjYHCnle44o2wuIS3hVgLxuX\r\n1Sg6HSdRhiY48OIgAr1vtlT7aZ1k1S95qPYs2WD+x9XYT49ymv/g5YnTTWI39VzG\r\nDdapUhc8xft3RnuDWj/FGfV9ZGPPuYuH8coVbAZDn5ra7FshBkE+oaf6ME2/NwBt\r\nXItitjNOeXXdE4tlukOl/51WyaG/OglS2ucjxD88DYG0wkfHVy8LAgrLau3KTlqk\r\nlLp1a53K1A3YSgRNKV+HS86t9hA/0zePb8V5DCG7RwIDAQABo28wbTAdBgNVHQ4E\r\nFgQUu7pCrAz/p6aK+wRiw5ePTyANl9YwHwYDVR0jBBgwFoAUu7pCrAz/p6aK+wRi\r\nw5ePTyANl9YwDwYDVR0TAQH/BAUwAwEB/zAaBgNVHREEEzARhwR/AAABgglsb2Nh\r\nbGhvc3QwDQYJKoZIhvcNAQELBQADggEBAF831goakUIDgHhQtLqxalJXcNhBbkLn\r\nSOtjNGtAEDmt62XFmLcGxukAbHsy0VHtaFG3JK2Zs6xcFLsz3Vdx/1bhQ17vaCd1\r\nvsIMtylln0Lm6/sp6AlZIGPMlOuEB3nZZztGr3G8R97BQ24I1oLkdjsrNGxkE6zS\r\nJxeWL3Is8V58kZYqWFiIXxuRjooWPTjDYAo9XBE+n1JTOtLUDbYa17Bu/oOL7eCe\r\nVDiqS9BSNWO9gwvV4PNrC4IjoHEBwOOICIiojiZjEnnQwmNsaWoCP+Yk51DcAsZj\r\nr5vOEU+IYRrrRa4sn3koclodkXFJJAtZyq+S2CN7uQroz3hX5bkqSIQ=\r\n-----END CERTIFICATE-----\r\n";
const TLS = { ca: CERT_PEM };
const ASSET = Buffer.from('seafile-cli-test-asset');

function listen(server) {
  return new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', () => resolve(server.address().port));
  });
}

async function close(server) {
  for (const socket of server.trackedSockets || []) socket.destroy();
  server.closeAllConnections?.();
  await new Promise((resolve) => server.close(resolve));
}

function startTarget({ tls = true, redirect = false } = {}) {
  const requests = [];
  const handler = (req, res) => {
    requests.push(req.url);
    if (redirect && req.url === '/start') {
      res.writeHead(302, { location: '/asset' });
      res.end();
      return;
    }
    res.writeHead(200, { 'content-type': 'application/octet-stream' });
    res.end(ASSET);
  };
  const server = tls
    ? https.createServer({ key: KEY_PEM, cert: CERT_PEM }, handler)
    : http.createServer(handler);
  server.on('tlsClientError', () => {});
  return { server, requests };
}

// Minimal CONNECT proxy: every tunnel is a TCP pipe to the requested authority.
function startProxy({ auth = null, rejectStatus = null } = {}) {
  const state = { connects: [], auths: [] };
  const sockets = [];
  const server = http.createServer((req, res) => {
    res.writeHead(405);
    res.end();
  });
  server.trackedSockets = sockets;
  server.on('connect', (req, clientSocket, head) => {
    sockets.push(clientSocket);
    state.connects.push(req.url);
    state.auths.push(req.headers['proxy-authorization'] || null);
    if (rejectStatus) {
      clientSocket.end(`HTTP/1.1 ${rejectStatus} Forbidden\r\ncontent-length: 0\r\n\r\n`);
      return;
    }
    if (auth && state.auths[state.auths.length - 1] !== auth) {
      clientSocket.end(
        'HTTP/1.1 407 Proxy Authentication Required\r\nproxy-authenticate: Basic realm="test"\r\ncontent-length: 0\r\n\r\n',
      );
      return;
    }
    const split = req.url.lastIndexOf(':');
    const host = req.url.slice(0, split);
    const port = Number(req.url.slice(split + 1));
    const upstream = net.connect(port, host, () => {
      clientSocket.write('HTTP/1.1 200 Connection Established\r\n\r\n');
      if (head && head.length) upstream.write(head);
      upstream.pipe(clientSocket);
      clientSocket.pipe(upstream);
    });
    sockets.push(upstream);
    upstream.on('error', () => clientSocket.destroy());
    clientSocket.on('error', () => upstream.destroy());
  });
  return { server, state };
}

async function closedPort() {
  const server = net.createServer();
  const port = await listen(server);
  await close(server);
  return port;
}

test('downloads directly when no proxy variable is set', async () => {
  const target = startTarget({ tls: false });
  const targetPort = await listen(target.server);
  try {
    const body = await fetchBuffer(`http://127.0.0.1:${targetPort}/asset`, { env: {} });
    assert.deepEqual(body, ASSET);
    assert.deepEqual(target.requests, ['/asset']);
  } finally {
    await close(target.server);
  }
});

test('https downloads tunnel through an HTTP CONNECT proxy', async () => {
  const target = startTarget();
  const proxy = startProxy();
  const targetPort = await listen(target.server);
  const proxyPort = await listen(proxy.server);
  try {
    const body = await fetchBuffer(`https://127.0.0.1:${targetPort}/asset`, {
      env: { HTTPS_PROXY: `http://127.0.0.1:${proxyPort}` },
      tls: TLS,
    });
    assert.deepEqual(body, ASSET);
    assert.deepEqual(proxy.state.connects, [`127.0.0.1:${targetPort}`]);
    assert.deepEqual(target.requests, ['/asset']);
  } finally {
    await close(target.server);
    await close(proxy.server);
  }
});

test('NO_PROXY host:port match connects directly', async () => {
  const target = startTarget();
  const proxy = startProxy();
  const targetPort = await listen(target.server);
  const proxyPort = await listen(proxy.server);
  try {
    const body = await fetchBuffer(`https://127.0.0.1:${targetPort}/asset`, {
      env: {
        HTTPS_PROXY: `http://127.0.0.1:${proxyPort}`,
        NO_PROXY: `example.com, 127.0.0.1:${targetPort}`,
      },
      tls: TLS,
    });
    assert.deepEqual(body, ASSET);
    assert.equal(proxy.state.connects.length, 0);
  } finally {
    await close(target.server);
    await close(proxy.server);
  }
});

test('NO_PROXY wildcard bypasses the proxy', async () => {
  const target = startTarget();
  const proxy = startProxy();
  const targetPort = await listen(target.server);
  const proxyPort = await listen(proxy.server);
  try {
    const body = await fetchBuffer(`https://127.0.0.1:${targetPort}/asset`, {
      env: { HTTPS_PROXY: `http://127.0.0.1:${proxyPort}`, NO_PROXY: '*' },
      tls: TLS,
    });
    assert.deepEqual(body, ASSET);
    assert.equal(proxy.state.connects.length, 0);
  } finally {
    await close(target.server);
    await close(proxy.server);
  }
});

test('proxy URL credentials become Proxy-Authorization: Basic', async () => {
  const expected = `Basic ${Buffer.from('user:p@ss').toString('base64')}`;
  const target = startTarget();
  const proxy = startProxy({ auth: expected });
  const targetPort = await listen(target.server);
  const proxyPort = await listen(proxy.server);
  try {
    const body = await fetchBuffer(`https://127.0.0.1:${targetPort}/asset`, {
      env: { HTTPS_PROXY: `http://user:p@ss@127.0.0.1:${proxyPort}` },
      tls: TLS,
    });
    assert.deepEqual(body, ASSET);
    assert.deepEqual(proxy.state.auths, [expected]);
  } finally {
    await close(target.server);
    await close(proxy.server);
  }
});

test('a rejected CONNECT reports an actionable proxy error', async () => {
  const target = startTarget();
  const proxy = startProxy({ rejectStatus: 403 });
  const targetPort = await listen(target.server);
  const proxyPort = await listen(proxy.server);
  try {
    await assert.rejects(
      fetchBuffer(`https://127.0.0.1:${targetPort}/asset`, {
        env: { HTTPS_PROXY: `http://127.0.0.1:${proxyPort}` },
        tls: TLS,
      }),
      (error) => {
        assert.ok(error instanceof InstallError);
        assert.match(error.message, /refused CONNECT/);
        assert.match(error.message, /HTTP 403/);
        assert.ok(error.hints.join('\n').includes('HTTPS_PROXY'));
        return true;
      },
    );
    assert.equal(target.requests.length, 0);
  } finally {
    await close(target.server);
    await close(proxy.server);
  }
});

test('an unreachable proxy reports an actionable error without credentials', async () => {
  const proxyPort = await closedPort();
  await assert.rejects(
    fetchBuffer('https://github.com/example/asset', {
      env: { HTTPS_PROXY: `http://user:hunter2@127.0.0.1:${proxyPort}` },
    }),
    (error) => {
      assert.ok(error instanceof InstallError);
      assert.match(error.message, /could not reach proxy/);
      assert.doesNotMatch(error.message, /hunter2/);
      assert.doesNotMatch(error.hints.join('\n'), /hunter2/);
      assert.ok(error.hints.join('\n').includes('HTTPS_PROXY'));
      return true;
    },
  );
});

test('redirects continue through the same proxy', async () => {
  const target = startTarget({ redirect: true });
  const proxy = startProxy();
  const targetPort = await listen(target.server);
  const proxyPort = await listen(proxy.server);
  try {
    const body = await fetchBuffer(`https://127.0.0.1:${targetPort}/start`, {
      env: { HTTPS_PROXY: `http://127.0.0.1:${proxyPort}` },
      tls: TLS,
    });
    assert.deepEqual(body, ASSET);
    assert.deepEqual(proxy.state.connects, [
      `127.0.0.1:${targetPort}`,
      `127.0.0.1:${targetPort}`,
    ]);
    assert.deepEqual(target.requests, ['/start', '/asset']);
  } finally {
    await close(target.server);
    await close(proxy.server);
  }
});

test('download timeout is 300s and its error points at the proxy settings', async () => {
  assert.equal(DOWNLOAD_TIMEOUT_MS, 300000);
  const server = http.createServer(() => {});
  const port = await listen(server);
  try {
    await assert.rejects(
      fetchBuffer(`http://127.0.0.1:${port}/asset`, { env: {}, timeoutMs: 100 }),
      (error) => {
        assert.match(error.message, /timed out after/);
        assert.match(error.message, /HTTPS_PROXY/);
        assert.match(error.message, /SEAFILE_CLI_DOWNLOAD_BASE/);
        return true;
      },
    );
  } finally {
    await close(server);
  }
});

test('parseProxyUrl handles scheme-less URLs, credentials and default ports', () => {
  assert.deepEqual(parseProxyUrl('proxy.example.com'), {
    host: 'proxy.example.com',
    port: 80,
    label: 'proxy.example.com',
    auth: null,
  });
  assert.deepEqual(parseProxyUrl('http://user:p@ss@proxy.example.com:3128'), {
    host: 'proxy.example.com',
    port: 3128,
    label: 'proxy.example.com:3128',
    auth: `Basic ${Buffer.from('user:p@ss').toString('base64')}`,
  });
  assert.throws(() => parseProxyUrl('socks5://proxy.example.com:1080'), /only http:\/\/ proxies/);
  assert.throws(() => parseProxyUrl('http://user:%zz@proxy.example.com'), /percent-encoding/);
});

test('noProxyMatches supports lists, suffixes and host:port entries', () => {
  const env = { NO_PROXY: 'localhost, .example.com, api.internal:8443, *.corp.test' };
  assert.equal(noProxyMatches(new URL('https://localhost/'), env), true);
  assert.equal(noProxyMatches(new URL('https://example.com/'), env), true);
  assert.equal(noProxyMatches(new URL('https://deep.sub.example.com/'), env), true);
  assert.equal(noProxyMatches(new URL('https://notexample.com/'), env), false);
  assert.equal(noProxyMatches(new URL('https://api.internal:8443/'), env), true);
  assert.equal(noProxyMatches(new URL('https://api.internal:443/'), env), false);
  assert.equal(noProxyMatches(new URL('https://node.corp.test/'), env), true);
  assert.equal(noProxyMatches(new URL('https://corp.test/'), env), false);
  assert.equal(noProxyMatches(new URL('https://anything.test/'), { no_proxy: '*' }), true);
});

test('proxyFor selects by target protocol and honors NO_PROXY', () => {
  const env = {
    HTTPS_PROXY: 'http://secure-proxy:8443',
    HTTP_PROXY: 'http://plain-proxy:8080',
    ALL_PROXY: 'http://fallback:1080',
  };
  assert.equal(proxyFor(new URL('https://example.com/'), env).label, 'secure-proxy:8443');
  assert.equal(proxyFor(new URL('http://example.com/'), env).label, 'plain-proxy:8080');
  assert.equal(proxyFor(new URL('http://example.com/'), { ALL_PROXY: 'http://fallback:1080' }).label, 'fallback:1080');
  assert.equal(
    proxyFor(new URL('https://example.com/'), { ...env, NO_PROXY: 'example.com' }),
    null,
  );
});
