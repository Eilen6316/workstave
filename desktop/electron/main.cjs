// Thin Electron main process: discovers the local Workstave Daemon via daemon.json and
// proxies allowlisted HTTP/JSON + SSE calls over IPC. The bearer token never enters the
// renderer process, and closing this window only detaches SSE streams without stopping the
// Daemon or any background Work/Task (Engineering Contracts C5.1).
const { app, BrowserWindow, ipcMain } = require('electron');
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

function readRuntimeInfo() {
  const file = path.join(defaultStateDir(), 'daemon.json');
  const raw = fs.readFileSync(file, 'utf8');
  const parsed = JSON.parse(raw);
  if (!parsed || typeof parsed.url !== 'string' || typeof parsed.token !== 'string') {
    throw new Error('Invalid daemon.json runtime discovery file');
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
  const resp = await fetch(info.url + apiPath, { method, headers, body: payload });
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
  const info = readRuntimeInfo();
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
        for (const line of frame.split(/\r?\n/)) {
          if (line.startsWith('data:')) {
            dataLines.push(line.slice(5).trimStart());
          }
        }
        if (dataLines.length > 0 && mainWindow && !mainWindow.isDestroyed()) {
          try {
            const evt = JSON.parse(dataLines.join('\n'));
            mainWindow.webContents.send('workstave:event', evt);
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
    width: 1280,
    height: 820,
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

ipcMain.handle('workstave:request', async (_event, { method, path: apiPath, body }) => {
  return daemonFetch(method, apiPath, body);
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
