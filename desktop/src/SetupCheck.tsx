import { UpdateControls, type useUpdates } from './Updates';
import type { useOptIn } from './usePreferences';
import { useEffect, useRef, useState } from 'react';
import type { HarnessInfo, RuntimeMeta } from './types';
import type { Locale, Messages } from './i18n';
import { formatHarnessName } from './i18n';
import { HARNESS_OPTIONS } from './HarnessSelect';

export function SetupCheck({
  t,
  locale,
  connected,
  starting,
  harnesses,
  meta,
  folder,
  refresh,
  start,
  close,
  configure,
  defaultAssistant,
  choose,
  alerts,
  updates,
}: {
  t: Messages;
  locale: Locale;
  connected: boolean;
  starting: boolean;
  harnesses: HarnessInfo[];
  meta: RuntimeMeta | null;
  folder?: string;
  refresh: () => Promise<void>;
  start: () => Promise<void>;
  close: () => void;
  configure: () => void;
  defaultAssistant: string;
  choose: (id: string) => void;
  alerts: ReturnType<typeof useOptIn>;
  updates: ReturnType<typeof useUpdates>;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [checking, setChecking] = useState(false);
  const [temporary, setTemporary] = useState(false);
  const zh = locale === 'zh-CN';
  const unknown = zh ? '未检测' : 'Not checked';
  const missing = zh ? '未找到' : 'Not found';
  const installed = zh ? '已检测到' : 'Detected';
  useEffect(() => {
    const node = dialog.current!;
    node.showModal();
    return () => node.close();
  }, []);
  const rows = [
    [
      zh ? '本地服务' : 'Local service',
      connected ? t.daemonConnected : starting ? t.daemonStarting : t.daemonDisconnected,
    ],
    ['Git', meta?.gitVersion ?? (meta ? missing : unknown)],
    [
      meta?.hasLocalBin ? 'Workstave' : 'Go',
      meta?.hasLocalBin
        ? zh
          ? '本地程序'
          : 'Local binary'
        : (meta?.goVersion ?? (meta ? missing : unknown)),
    ],
    ...HARNESS_OPTIONS.map((id) => {
      const info = connected && harnesses.find((h) => h.id === id);
      return [formatHarnessName(id), !info ? unknown : info.installed ? installed : t.notInstalled];
    }),
    [t.workDirLabel, folder || (zh ? '未指定（可选）' : 'Not selected (optional)')],
  ];
  return (
    <dialog className="setup-check" ref={dialog} aria-label={t.setup} onCancel={close}>
      <div className="modal-head">
        <h2>{t.setup}</h2>
        <button className="btn-icon" aria-label={t.close} onClick={close}>
          ✕
        </button>
      </div>
      <div className="modal-body">
        <label>
          <input
            className="native-alerts"
            type="checkbox"
            checked={alerts.enabled}
            onChange={(e) => alerts.change(e.target.checked)}
          />{' '}
          {zh ? '窗口在后台时发送任务系统通知' : 'Notify me about tasks in the background'}
        </label>
        {alerts.temporary && <span role="status">{t.marksError}</span>}
        <UpdateControls updates={updates} zh={zh} />
        <dl>
          {rows.map(([key, value]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
        {connected && harnesses.some((h) => h.installed) && (
          <label className="field-group">
            {zh ? '新项目默认助手' : 'Default for new projects'}
            <select
              className="input assistant-default"
              value={defaultAssistant}
              onChange={(e) => {
                try {
                  choose(e.target.value);
                  setTemporary(false);
                } catch {
                  setTemporary(true);
                }
              }}
            >
              {harnesses
                .filter((h) => h.installed)
                .map((h) => (
                  <option key={h.id} value={h.id}>
                    {formatHarnessName(h.id)} ·{' '}
                    {h.default_model || (zh ? '本地默认模型' : 'CLI default')}
                  </option>
                ))}
            </select>
            {temporary && <span role="status">{t.marksError}</span>}
          </label>
        )}
        {!connected && (
          <p>
            {meta && !meta.hasLocalBin && !meta.goVersion
              ? zh
                ? '请先构建 bin/workstave 或安装项目要求的 Go 版本。'
                : 'Build bin/workstave or install the Go version required by the project.'
              : t.daemonAutoConnectHint}
          </p>
        )}
        {meta && !meta.gitVersion && (
          <p>
            {zh
              ? '需要使用隔离分支时，请安装 Git 并重启桌面端。'
              : 'Install Git and restart the app to use isolated branches.'}
          </p>
        )}
        {connected && (
          <p>
            {harnesses.some((h) => h.installed)
              ? zh
                ? '请在对应助手的命令行中完成登录。这里仅检查安装状态。'
                : 'Sign in through the assistant CLI. This check only detects installation.'
              : t.installHint}
          </p>
        )}
      </div>
      <div className="modal-foot">
        <button
          className="btn"
          disabled={checking}
          onClick={async () => {
            setChecking(true);
            try {
              await refresh();
            } finally {
              setChecking(false);
            }
          }}
        >
          {t.refresh}
        </button>
        {connected ? (
          <button className="btn btn-primary" onClick={configure}>
            {t.newWork}
          </button>
        ) : (
          <button className="btn btn-primary" disabled={starting} onClick={start}>
            {t.daemonStartButton}
          </button>
        )}
      </div>
    </dialog>
  );
}
