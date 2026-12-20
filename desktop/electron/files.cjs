const fs = require('node:fs/promises');
const path = require('node:path');
const { constants } = require('node:fs');
const limit = 256 * 1024;

function allowed(name) {
  return (
    typeof name === 'string' &&
    !!name &&
    !/[\\/:\x00-\x1f]/.test(name) &&
    !/[. ]$/.test(name) &&
    !/^([.]git|[.]ssh|[.]aws|[.]gnupg|[.]env(?:[.].*)?|id_rsa|id_ed25519|.*[.](pem|key|p12))$/i.test(
      name
    )
  );
}

async function inspectProject(root, parts) {
  if (!root || !path.isAbsolute(root) || !Array.isArray(parts) || !parts.every(allowed))
    throw Error('Invalid path');
  let file = await fs.realpath(root);
  if (file === path.parse(file).root) throw Error('Invalid root');
  let info = await fs.lstat(file);
  for (const name of parts) {
    file = path.join(file, name);
    info = await fs.lstat(file);
    if (info.isSymbolicLink()) throw Error('Link');
  }
  if ((await fs.realpath(file)) !== file) throw Error('Unexpected path');
  if (info.isDirectory()) {
    const entries = (await fs.readdir(file, { withFileTypes: true }))
      .filter((e) => allowed(e.name) && (e.isFile() || e.isDirectory()))
      .map((e) => ({ name: e.name, folder: e.isDirectory() }))
      .sort((a, b) => Number(b.folder) - Number(a.folder) || a.name.localeCompare(b.name));
    return { entries };
  }
  if (!info.isFile() || info.size > limit || info.nlink !== 1) throw Error('Unsupported file');
  const fd = await fs.open(
    file,
    constants.O_RDONLY | (constants.O_NOFOLLOW || 0) | (constants.O_NONBLOCK || 0)
  );
  try {
    const stat = await fd.stat();
    if (!stat.isFile() || info.dev !== stat.dev || info.ino !== stat.ino || stat.size > limit)
      throw Error('Changed file');
    const buffer = Buffer.alloc(limit + 1);
    let n = 0;
    while (n < buffer.length) {
      const { bytesRead } = await fd.read(buffer, n, buffer.length - n, n);
      if (!bytesRead) break;
      n += bytesRead;
    }
    const data = buffer.subarray(0, n);
    if (n > limit || data.includes(0)) throw Error('Unsupported text');
    return { text: new TextDecoder('utf-8', { fatal: true }).decode(data) };
  } finally {
    await fd.close();
  }
}
module.exports = { inspectProject };
