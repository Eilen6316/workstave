// Exercise the built renderer, Electron preload and IPC against an isolated loopback fixture.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { createServer } = require('node:http');
const { mkdtempSync, writeFileSync, rmSync } = require('node:fs');
const { tmpdir } = require('node:os');
const { join } = require('node:path');
const { randomUUID } = require('node:crypto');
const { _electron } = require('playwright-core');

async function launch(t, respond) {
  const dir = mkdtempSync(join(tmpdir(), 'workstave-ui-'));
  const token = randomUUID();
  const server = createServer(async (req, res) => {
    if (req.headers.authorization !== 'Bearer ' + token) return res.writeHead(401).end();
    const path = req.url.split('?')[0];
    if (path.endsWith('/events/stream')) {
      res.writeHead(200, { 'Content-Type': 'text/event-stream' });
      res.write(': connected\n\n');
      return;
    }
    let raw = '';
    for await (const chunk of req) raw += chunk;
    const data = await respond(path, raw && JSON.parse(raw));
    res.writeHead(data?.error ? 409 : 200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify(data ?? {}));
  });
  let app;
  t.after(async () => {
    await app?.close();
    server.close();
    server.closeAllConnections();
    rmSync(dir, { recursive: true, force: true });
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const url = 'http://127.0.0.1:' + server.address().port;
  writeFileSync(join(dir, 'daemon.json'), JSON.stringify({ url, token }), { mode: 0o600 });
  app = await _electron.launch({
    args: ['.', '--user-data-dir=' + dir],
    env: { ...process.env, WORKSTAVE_STATE_DIR: dir, WORKSTAVE_DEV_URL: '' },
  });
  const page = await app.firstWindow();
  page.setDefaultTimeout(7000);
  return page;
}

test(
  'switching chats ignores a late response and sends to the visible chat',
  { timeout: 30000 },
  async (t) => {
    const slow = Promise.withResolvers();
    const requested = Promise.withResolvers();
    const sent = [];
    const page = await launch(t, async (path, body) => {
      if (path === '/v1/works') return { works: [{ ID: 'w', MainHarness: 'codex', WorkingDir: '' }] };
      if (path.endsWith('/conversations'))
        return {
          conversations: [
            { ID: 'a', WorkID: 'w', Title: 'Alpha' },
            { ID: 'b', WorkID: 'w', Title: 'Beta' },
          ],
        };
      if (path.endsWith('/a/messages')) {
        requested.resolve();
        await slow.promise;
        return { messages: [{ ID: 'old', Role: 'assistant', Body: 'Stale message', CreatedAt: 1 }] };
      }
      if (path.endsWith('/b/messages')) {
        if (body) sent.push(body.body);
        return {
          messages: ['Beta message', ...sent].map((Body, i) => ({
            ID: String(i),
            Role: 'user',
            Body,
            CreatedAt: 1,
          })),
        };
      }
    });
    await page.locator('.chat-row.active').waitFor();
    await requested.promise;
    await page.locator('.chat-row').filter({ hasText: 'Beta' }).click();
    await page.getByText('Beta message', { exact: true }).first().waitFor();
    slow.resolve();
    await page.getByRole('button', { name: /^(Dark|Light) mode$/ }).click();
    const theme = await page.evaluate(() => localStorage.getItem('workstave.theme'));
    assert.ok(['light', 'dark'].includes(theme));
    assert.equal(await page.locator('html.dark').count(), Number(theme === 'dark'));
    assert.equal(await page.locator('.nx-bubble').first().innerText(), 'Beta message');
    await page.locator('textarea').fill('Send once');
    await page.locator('textarea').press('Enter');
    await page.locator('.nx-bubble').filter({ hasText: 'Send once' }).waitFor();
    assert.deepEqual(sent, ['Send once']);
  }
);
