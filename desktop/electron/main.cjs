// Thin Electron main process: discovers the local Workstave Daemon via daemon.json and
// proxies allowlisted HTTP/JSON + SSE calls over IPC. The bearer token never enters the
// renderer process, and closing this window only detaches SSE streams without stopping the
// Daemon or any background Work/Task (Engineering Contracts C5.1).
const { app, BrowserWindow, clipboard, dialog, ipcMain, Notification } = require('electron');
const { spawn, execFile } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { readStream } = require('./stream.cjs');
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
    resp = await fetch(info.url + apiPath, { method, headers, body: payload, signal: apiPath === '/v1/health' ? AbortSignal.timeout(2500) : undefined });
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
  const controller = new AbortController();
  sseController = controller;
  const emit = (kind, payload) => {
    if (!controller.signal.aborted && mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send('workstave:' + kind, payload);
    }
  };
  try {
    await readStream({ info: readRuntimeInfo(), workID, afterCursor, signal: controller.signal, emit });
  } catch (err) {
    emit('stream-error', { workID, message: String(err.message || err) });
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

function versionOf(command, args, prefix) {
  return new Promise(resolve => {
    execFile(command, args, {
      timeout: 2000, windowsHide: true, maxBuffer: 4096,
      env: { ...process.env, GOTOOLCHAIN: 'local' },
    }, (err, stdout) => {
      const line = stdout?.trim().split('\n')[0];
      resolve(!err && line?.startsWith(prefix) ? line.slice(0, 80) : null);
    });
  });
}

ipcMain.handle('workstave:runtime-meta', async () => {
  const file = runtimeFilePath();
  const repoRoot = path.resolve(__dirname, '..', '..');
  const binName = process.platform === 'win32' ? 'workstave.exe' : 'workstave';
  const localBin = path.join(repoRoot, 'bin', binName);
  const hasLocalBin = fs.existsSync(localBin);
  const [gitVersion, goVersion] = await Promise.all([
    versionOf('git', ['--version'], 'git version '),
    hasLocalBin ? null : versionOf('go', ['version'], 'go version '),
  ]);
  return {
    gitVersion,
    goVersion,
    stateDir: defaultStateDir(),
    runtimeFile: file,
    repoRoot,
    hasLocalBin,
    found: fs.existsSync(file),
  };
});

function resolveDaemonCommand(repoRoot) {
  const binName = process.platform === 'win32' ? 'workstave.exe' : 'workstave';
  const localBin = path.join(repoRoot, 'bin', binName);
  if (fs.existsSync(localBin)) {
    return { cmd: localBin, args: ['daemon'] };
  }
  return { cmd: 'go', args: ['run', './cmd/workstave', 'daemon'] };
}

let starting;
ipcMain.handle('workstave:start-daemon', () => {
  if (!starting) starting = startDaemon().finally(() => { starting = null; });
  return starting;
});

async function startDaemon() {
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
    let startError;
    child.once('error', err => { startError = err; });
    child.unref();

    const deadline = Date.now() + 12000;
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 250));
      if (startError) throw startError;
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
}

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

ipcMain.handle('workstave:files', async (event, { workID, parts }) => {
  try {
    if (event.senderFrame !== mainWindow?.webContents.mainFrame) return null;
    const { work } = await daemonFetch('GET', '/v1/works/' + encodeURIComponent(workID));
    if (work?.ID !== workID || work.ArchivedAt) return null;
    return await require('./files.cjs').inspectProject(work.WorkingDir, parts);
  } catch {
    // The renderer reports an unavailable preview without exposing host paths.
    return null;
  }
});

const taskNotices = new Map([
  ['pending_acceptance', ['Task ready for review', '任务待验收']],
  ['completed', ['Task accepted', '任务已完成']],
  ['failed', ['Task failed', '任务执行失败']],
  ['needs_reconciliation', ['Check task result', '请确认任务结果']],
]);

ipcMain.handle('workstave:notify', (event, state, zh) => {
  const win = mainWindow;
  const labels = taskNotices.get(state);
  if (!win || event.senderFrame !== win.webContents.mainFrame || win.isFocused() ||
      !labels || !Notification.isSupported()) return false;
  const notice = new Notification({ title: 'Workstave', body: labels[zh ? 1 : 0] });
  notice.on('click', () => {
    if (win.isDestroyed()) return;
    if (win.isMinimized()) win.restore();
    win.show();
    win.focus();
  });
  notice.show();
  return true;
});

let updates;
ipcMain.handle('workstave:updates', (event, action) => {
  if (!mainWindow || event.senderFrame !== mainWindow.webContents.mainFrame) return;
  if (!updates) {
    const { autoUpdater, shell } = require('electron');
    const supported = app.isPackaged && !process.mas && !process.windowsStore &&
      (process.platform === 'darwin' || (process.platform === 'win32' &&
       fs.existsSync(path.join(path.dirname(process.execPath), '..', 'Update.exe'))));
    updates = require('./updates.cjs').createUpdates({
      native: supported ? autoUpdater : null,
      version: app.getVersion(), platform: process.platform, arch: process.arch,
      request: fetch, open: url => shell.openExternal(url),
    });
  }
  return updates(action);
});
