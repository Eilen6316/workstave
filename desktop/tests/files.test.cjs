const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { inspectProject } = require('../electron/files.cjs');
test('workbench reads bounded text and excludes links, private files and invalid paths', async (t) => {
  const dir = await fs.mkdtemp(path.join(require('node:os').tmpdir(), 'preview-'));
  t.after(() => fs.rm(dir, { recursive: true, force: true }));
  await fs.mkdir(path.join(dir, 'src'));
  await fs.writeFile(path.join(dir, 'src', 'a.txt'), '示例');
  await fs.writeFile(path.join(dir, '.env'), 'private');
  await fs.writeFile(path.join(dir, 'binary'), Buffer.from([0, 3]));
  await fs.writeFile(path.join(dir, 'large'), 'x'.repeat(262145));
  await fs.symlink(dir, path.join(dir, 'alias'), 'junction');
  assert.deepEqual(
    (await inspectProject(dir, [])).entries.map((e) => e.name),
    ['src', 'binary', 'large']
  );
  assert.equal((await inspectProject(dir, ['src', 'a.txt'])).text, '示例');
  for (const name of ['..', '/', 'src/a.txt', 'alias', '.env', 'binary', 'large'])
    await assert.rejects(inspectProject(dir, [name]));
});
