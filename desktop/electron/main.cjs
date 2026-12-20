// Thin Electron main process: discovers the local Workstave Daemon via daemon.json and
// proxies allowlisted HTTP/JSON + SSE calls over IPC. The bearer token never enters the
// renderer process, and closing this window only detaches SSE streams without stopping the
// Daemon or any background Work/Task (Engineering Contracts C5.1).
const { app, BrowserWindow, clipboard, dialog, ipcMain } = require('electron');
const { spawn } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

let mainWindow = null;
let sseController = null;

function defaultStateDir() {
  if (process.env.WORKSTAVE_STATE_DIR) {
    return process.env.WORKSTAVE_STATE_DIR;
  }
  if (process.platform === 'win32' && process.env.APPDATA) {
    return path.join(process.env.APPDATA, 'workstave');
  }
  if (process.platform === 'darwin') {
    return path.join(os.homedir(), 'Library', 'Application Support', 'workstave');
  }
  const xdg = process.env.XDG_CONFIG_HOME || path.join(os.homedir(), '.config');
  return path.join(xdg, 'workstave');
}

function runtimeFilePath() {
  return path.join(defaultStateDir(), 'daemon.json');
}

function readRuntimeInfo() {
  const file = runtimeFilePath();
  let raw;
  try {
    raw = fs.readFileSync(file, 'utf8');
  } catch (err) {
    if (err && err.code === 'ENOENT') {
      throw new Error(`DAEMON_NOT_RUNNING:${file}`);
    }
    throw err;
  }
  const parsed = JSON.parse(raw);
  if (!parsed || typeof parsed.url !== 'string' || typeof parsed.token !== 'string') {
    throw new Error(`DAEMON_INVALID_CONFIG:${file}`);
  }
  const u = new URL(parsed.url);
  if (u.hostname !== '127.0.0.1' && u.hostname !== 'localhost' && u.hostname !== '[::1]') {
    throw new Error(`Refusing non-loopback Daemon URL: ${parsed.url}`);
  }
  return { url: parsed.url.replace(/\/+$/, ''), token: parsed.token, pid: parsed.pid || 0 };
}

async function daemonFetch(method, apiPath, body) {
  if (typeof apiPath !== 'string' || !apiPath.startsWith('/v1/')) {
    throw new Error(`Disallowed Daemon API path: ${apiPath}`);
  }
  const info = readRuntimeInfo();
  const headers = { Authorization: `Bearer ${info.token}` };
  let payload;
  if (body !== undefined && body !== null) {
    headers['Content-Type'] = 'application/json';
    payload = JSON.stringify(body);
  }
  let resp;
  try {
    resp = await fetch(info.url + apiPath, { method, headers, body: payload });
  } catch {
    throw new Error(`DAEMON_UNREACHABLE:${info.url}`);
  }
  const text = await resp.text();
  let json = null;
  try {
    json = text ? JSON.parse(text) : null;
  } catch {
    json = { raw: text };
  }
  if (!resp.ok) {
    const msg = (json && json.error) || `Daemon API returned HTTP ${resp.status}`;
    throw new Error(msg);
  }
  return json;
}

function stopSSE() {
  if (sseController) {
    sseController.abort();
    sseController = null;
  }
}

async function startSSE(workID, afterCursor) {
  stopSSE();
  let info;
  try {
    info = readRuntimeInfo();
  } catch (err) {
    if (mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send('workstave:stream-error', String(err.message || err));
    }
    return;
  }
  const controller = new AbortController();
  sseController = controller;
  const headers = {
    Authorization: `Bearer ${info.token}`,
    Accept: 'text/event-stream',
  };
  if (afterCursor && Number(afterCursor) > 0) {
    headers['Last-Event-ID'] = String(afterCursor);
  }
  const url = `${info.url}/v1/works/${encodeURIComponent(workID)}/events/stream`;
  try {
    const resp = await fetch(url, { headers, signal: controller.signal });
    if (!resp.ok || !resp.body) {
      throw new Error(`SSE stream failed with HTTP ${resp.status}`);
    }
    const decoder = new TextDecoder();
    let buffer = '';
    for await (const chunk of resp.body) {
      buffer += decoder.decode(chunk, { stream: true });
      let idx;
      while ((idx = buffer.indexOf('\n\n')) !== -1) {
        const frame = buffer.slice(0, idx);
        buffer = buffer.slice(idx + 2);
        const dataLines = [];
        let eventName = '';
        for (const line of frame.split(/\r?\n/)) {
          if (line.startsWith('event:')) {
            eventName = line.slice(6).trim();
          } else if (line.startsWith('data:')) {
            dataLines.push(line.slice(5).trimStart());
          }
        }
        if (dataLines.length > 0 && mainWindow && !mainWindow.isDestroyed()) {
          try {
            const evt = JSON.parse(dataLines.join('\n'));
            if (eventName === 'live.delta' || eventName === 'live.clear' || eventName === 'live.console') {
              mainWindow.webContents.send('workstave:live', evt);
            } else {
              mainWindow.webContents.send('workstave:event', evt);
            }
          } catch {
            // Ignore malformed SSE payload
          }
        }
      }
    }
  } catch (err) {
    if (!controller.signal.aborted && mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send('workstave:stream-error', String(err.message || err));
    }
  }
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1240,
    height: 800,
    minWidth: 900,
    minHeight: 600,
    backgroundColor: '#FAFAFA',
    autoHideMenuBar: true,
    title: 'Workstave',
    webPreferences: {
      preload: path.join(__dirname, 'preload.cjs'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });
  const devURL = process.env.WORKSTAVE_DEV_URL;
  if (devURL) {
    mainWindow.loadURL(devURL);
  } else {
    mainWindow.loadFile(path.join(__dirname, '..', 'dist', 'index.html'));
  }
  mainWindow.on('closed', () => {
    stopSSE();
    mainWindow = null;
  });
}

ipcMain.handle('workstave:runtime-meta', async () => {
  const file = runtimeFilePath();
  const repoRoot = path.resolve(__dirname, '..', '..');
  const binName = process.platform === 'win32' ? 'workstave.exe' : 'workstave';
  const localBin = path.join(repoRoot, 'bin', binName);
  return {
    stateDir: defaultStateDir(),
    runtimeFile: file,
    repoRoot,
    hasLocalBin: fs.existsSync(localBin),
    found: fs.existsSync(file),
  };
});

function resolveDaemonCommand(repoRoot) {
  const binName = process.platform === 'win32' ? 'workstave.exe' : 'workstave';
  const localBin = path.join(repoRoot, 'bin', binName);
  if (fs.existsSync(localBin)) {
    return { cmd: localBin, args: ['daemon'] };
  }
  const preferredGo =
    process.platform === 'win32' && fs.existsSync('D:\\env\\go1.26.11-amd64\\bin\\go.exe')
      ? 'D:\\env\\go1.26.11-amd64\\bin\\go.exe'
      : 'go';
  return { cmd: preferredGo, args: ['run', './cmd/workstave', 'daemon'] };
}

ipcMain.handle('workstave:start-daemon', async () => {
  try {
    // If already healthy, return immediately.
    try {
      await daemonFetch('GET', '/v1/health');
      return { ok: true, alreadyRunning: true };
    } catch {
      // Not running yet; spawn detached Daemon process (C5.1: independent lifecycle).
    }
    const repoRoot = path.resolve(__dirname, '..', '..');
    const { cmd, args } = resolveDaemonCommand(repoRoot);
    const child = spawn(cmd, args, {
      cwd: repoRoot,
      detached: true,
      stdio: 'ignore',
      windowsHide: true,
    });
    child.unref();

    const deadline = Date.now() + 12000;
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 250));
      try {
        await daemonFetch('GET', '/v1/health');
        return { ok: true, alreadyRunning: false };
      } catch {
        // Still starting up
      }
    }
    return { ok: false, error: 'Daemon started but did not become ready within 12 seconds.' };
  } catch (err) {
    return { ok: false, error: String(err instanceof Error ? err.message : err) };
  }
});

ipcMain.handle('workstave:pick-directory', async () => {
  const res = await dialog.showOpenDialog(mainWindow || undefined, {
    properties: ['openDirectory'],
  });
  if (res.canceled || !res.filePaths || res.filePaths.length === 0) {
    return null;
  }
  return res.filePaths[0];
});

ipcMain.handle('workstave:copy-text', async (_event, text) => {
  if (typeof text === 'string') {
    clipboard.writeText(text);
  }
  return true;
});

ipcMain.handle('workstave:request', async (_event, { method, path: apiPath, body }) => {
  try {
    const data = await daemonFetch(method, apiPath, body);
    return { ok: true, data };
  } catch (err) {
    return { ok: false, error: String(err instanceof Error ? err.message : err) };
  }
});

ipcMain.handle('workstave:stream:start', async (_event, { workID, afterCursor }) => {
  void startSSE(workID, afterCursor || 0);
  return { subscribed: true };
});

ipcMain.handle('workstave:stream:stop', async () => {
  stopSSE();
  return { subscribed: false };
});

app.whenReady().then(() => {
  createWindow();
  app.on('activate', () => {
    if (BrowserWindow.getAllWindows().length === 0) createWindow();
  });
});

app.on('window-all-closed', () => {
  stopSSE();
  if (process.platform !== 'darwin') app.quit();
});
