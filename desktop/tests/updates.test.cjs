const { test } = require('node:test');
const assert = require('node:assert/strict');
const { EventEmitter } = require('node:events');
const { createUpdates } = require('../electron/updates.cjs');

test('native checks use the fixed feed, avoid overlapping downloads and gate restart', async () => {
  const native = new EventEmitter();
  let checks = 0,
    restarts = 0,
    feed;
  native.setFeedURL = ({ url }) => (feed = url);
  native.checkForUpdates = () => checks++;
  native.quitAndInstall = () => restarts++;
  const run = createUpdates({ native, version: '0.2.3', platform: 'darwin', arch: 'arm64' });
  assert.equal((await run('read')).status, 'idle');
  assert.equal(checks, 0);
  await run('check');
  assert.equal(feed, 'https://update.electronjs.org/Eilen6316/workstave/darwin-arm64/0.2.3');
  native.emit('update-available');
  assert.equal((await run('check')).status, 'downloading');
  await run('install');
  assert.equal(restarts, 0);
  assert.equal(checks, 1);
  native.emit('error', new Error('offline'));
  assert.equal((await run('read')).status, 'error');
  await run('check');
  native.emit('update-not-available');
  assert.equal((await run('read')).status, 'current');
  await run('check');
  native.emit('update-downloaded');
  assert.equal((await run('check')).status, 'ready');
  await run('install');
  assert.equal(restarts, 1);
});

test('manual updates compare stable versions and never open a server-provided URL', async () => {
  let release,
    opened,
    requests = 0;
  const run = createUpdates({
    version: '1.9.1',
    open: (url) => (opened = url),
    request: async (url) => {
      requests++;
      assert.equal(url, 'https://api.github.com/repos/Eilen6316/workstave/releases/latest');
      return release ? { ok: true, json: async () => release } : { status: 404 };
    },
  });
  await run('read');
  await run('open');
  assert.equal(requests, 0);
  assert.equal(opened, undefined);
  assert.equal((await run('check')).status, 'none');
  for (const [tag_name, status] of [
    ['1.9.1', 'current'],
    ['0.11.5', 'current'],
    ['invalid', 'error'],
    ['v1.10.0', 'available'],
  ]) {
    release = { tag_name, html_url: 'https://example.invalid' };
    assert.equal((await run('check')).status, status);
  }
  assert.equal(opened, undefined);
  await run('open');
  assert.equal(opened, 'https://github.com/Eilen6316/workstave/releases/latest');
  release.prerelease = true;
  assert.equal((await run('check')).status, 'none');
});
