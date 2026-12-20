import { useState } from 'react';
import type { Locale, Messages } from './i18n';

export function WelcomeGuide({
  locale,
  t,
  dir,
  ready,
  setup,
  compose,
  configure,
}: {
  locale: Locale;
  t: Messages;
  dir: string;
  ready: boolean;
  setup: () => void;
  compose: () => void;
  configure: () => void;
}) {
  const zh = locale === 'zh-CN';
  const key = 'workstave.welcome.' + JSON.stringify(dir);
  const [hidden, hide] = useState(() => {
    try {
      return !!localStorage.getItem(key);
    } catch {
      return false;
    }
  });
  const [step, setStep] = useState(0);
  function finish() {
    hide(true);
    try {
      localStorage.setItem(key, 'done');
    } catch {
      /* Dismiss for this session. */
    }
  }
  const steps = zh
    ? [
        ['从一个目标开始', '项目中的对话共享任务和共识。先选助手，再写下你希望交付的结果。'],
        [
          '检查本地助手',
          ready ? '已检测到助手。请确保已在对应命令行登录。' : '打开环境检查，查看可用助手和安装提示。',
        ],
        ['准备第一个项目', '可以先选择工作目录，也可以直接写目标。只有发送后才会调用助手。'],
      ]
    : [
        [
          'Start with one goal',
          'Chats in a project share tasks and decisions. Choose an assistant and describe the result you want.',
        ],
        [
          'Check your local assistant',
          ready
            ? 'Assistant detected. Make sure you signed in through its CLI.'
            : 'Open Setup check to review available assistants and installation steps.',
        ],
        [
          'Prepare your first project',
          'Choose a project folder or start with a goal. The assistant runs only when you send a message.',
        ],
      ];
  if (hidden)
    return (
      <button
        className="drawer-link-btn guide-reopen"
        onClick={() => {
          setStep(0);
          hide(false);
        }}
      >
        {zh ? '重新查看引导' : 'Show guide'}
      </button>
    );
  return (
    <section className="welcome-guide" aria-live="polite">
      <div className="card-row">
        <strong>
          {step + 1}/3 · {steps[step][0]}
        </strong>
        <button className="drawer-link-btn" onClick={finish}>
          {zh ? '跳过' : 'Skip'}
        </button>
      </div>
      <p>{steps[step][1]}</p>
      <div className="actions-row">
        {step > 0 && (
          <button className="btn btn-sm" onClick={() => setStep(step - 1)}>
            {zh ? '上一步' : 'Back'}
          </button>
        )}
        {step === 1 && (
          <button className="btn btn-sm" onClick={setup}>
            {t.setup}
          </button>
        )}
        {step === 2 && (
          <button
            className="btn btn-sm"
            onClick={() => {
              finish();
              configure();
            }}
          >
            {t.newWork}
          </button>
        )}
        <button
          className="btn btn-primary btn-sm"
          onClick={() => {
            if (step < 2) setStep(step + 1);
            else {
              finish();
              compose();
            }
          }}
        >
          {step < 2 ? (zh ? '下一步' : 'Next') : zh ? '填写目标' : 'Write a goal'}
        </button>
      </div>
    </section>
  );
}
