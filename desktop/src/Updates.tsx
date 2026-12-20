import { useState, useEffect, useCallback } from 'react';
import { useOptIn } from './usePreferences';
import type { UpdateInfo, UpdateAction } from './types';

const labels = {
  idle: ['', ''],
  checking: ['Checking…', '检查中…'],
  downloading: ['Downloading…', '下载中…'],
  current: ['Up to date', '已是最新版本'],
  available: ['New release available', '发现新版本'],
  ready: ['Update ready for restart', '更新已就绪，重启后生效'],
  error: ['Update failed. Try again later.', '更新失败，请稍后重试'],
  none: ['No stable release found', '未找到稳定版'],
};
export function useUpdates(zh: boolean) {
  const opt = useOptIn('workstave.autoUpdates');
  const [info, setInfo] = useState<UpdateInfo>({ status: 'idle', version: '', native: false });
  const run = useCallback(async (action: UpdateAction) => {
    const api = window.workstave;
    if (!api) return;
    if (action === 'check') setInfo((old) => ({ ...old, status: 'checking' }));
    try {
      const result = await api.updates(action);
      if (result?.status) setInfo(result);
    } catch {
      setInfo((old) => ({ ...old, status: 'error' }));
    }
  }, []);
  useEffect(() => {
    void run('read');
  }, [run]);
  useEffect(() => {
    if (!opt.enabled) return;
    const first = setTimeout(() => void run('check'), 10000);
    const daily = setInterval(() => void run('check'), 86400000);
    return () => {
      clearTimeout(first);
      clearInterval(daily);
    };
  }, [opt.enabled, run]);
  const busy = info.status === 'checking' || info.status === 'downloading';
  useEffect(() => {
    if (!busy) return;
    const timer = setInterval(() => void run('read'), 2000);
    return () => clearInterval(timer);
  }, [busy, run]);
  return { opt, info, busy, run, description: labels[info.status][zh ? 1 : 0] };
}

export function UpdateControls({
  updates,
  zh,
}: {
  updates: ReturnType<typeof useUpdates>;
  zh: boolean;
}) {
  const { opt, info, busy, run, description } = updates;
  const ready = info.status === 'ready';
  return (
    <section className="update-controls">
      <label>
        <input type="checkbox" checked={opt.enabled} onChange={(e) => opt.change(e.target.checked)} />{' '}
        {zh ? '启动时及每天检查更新' : 'Check on startup and daily'} · v{info.version}
      </label>
      <p>
        {info.native
          ? zh
            ? '检查时自动下载更新，下次重启时安装。'
            : 'Checks download updates for the next restart.'
          : zh
            ? '检查 GitHub 发布版本，需手动更新。'
            : 'Check GitHub Releases for manual updates.'}
      </p>
      {opt.temporary && (
        <p role="status">{zh ? '仅本次有效' : 'Preference applies to this session only'}</p>
      )}
      <div className="actions-row">
        <button
          className="btn btn-sm"
          disabled={busy}
          onClick={() => void run(ready ? 'install' : 'check')}
        >
          {ready ? (zh ? '重启并安装' : 'Restart and install') : zh ? '检查更新' : 'Check for updates'}
        </button>
        {info.status === 'available' && (
          <button className="btn btn-sm" onClick={() => void run('open')}>
            {zh ? '查看发布页' : 'View release'}
          </button>
        )}
        <span role="status">{description}</span>
      </div>
    </section>
  );
}
