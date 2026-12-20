const repo = 'Eilen6316/workstave';

function newer(tag, version) {
  const parse = (value) => /^v?(\d+)\.(\d+)\.(\d+)$/.exec(value)?.slice(1).map(Number);
  const next = parse(tag);
  const current = parse(version);
  if (!next || !current) throw new Error('Unsupported release version');
  return next.some((part, i) => part > current[i] && next.slice(0, i).every((v, j) => v === current[j]));
}

function createUpdates({ native, version, platform, arch, request, open }) {
  let status = 'idle';
  const busy = () => status === 'checking' || status === 'downloading';
  if (native) {
    native.on('error', () => {
      status = 'error';
    });
    native.on('update-available', () => {
      status = 'downloading';
    });
    native.on('update-not-available', () => {
      status = 'current';
    });
    native.on('update-downloaded', () => {
      status = 'ready';
    });
  }
  return async function updates(action) {
    try {
      if (action === 'install' && status === 'ready') {
        native.quitAndInstall();
      } else if (action === 'open' && status === 'available') {
        await open('https://github.com/' + repo + '/releases/latest');
      } else if (action === 'check' && !busy() && status !== 'ready') {
        status = 'checking';
        if (native) {
          native.setFeedURL({
            url: 'https://update.electronjs.org/' + repo + '/' + platform + '-' + arch + '/' + version,
          });
          native.checkForUpdates();
        } else {
          const result = await request('https://api.github.com/repos/' + repo + '/releases/latest', {
            signal: AbortSignal.timeout(15000),
            redirect: 'error',
          });
          if (result.status === 404) status = 'none';
          else {
            if (!result.ok) throw new Error('Release lookup failed');
            const release = await result.json();
            status =
              release.draft || release.prerelease
                ? 'none'
                : newer(release.tag_name, version)
                  ? 'available'
                  : 'current';
          }
        }
      }
    } catch {
      status = 'error';
    }
    return { status, version, native: Boolean(native) };
  };
}
module.exports = { createUpdates };
