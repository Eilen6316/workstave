import type { Locale } from './i18n';

export function taskTemplates(locale: Locale) {
  return locale === 'zh-CN'
    ? [
        [
          '代码审查',
          '审查当前改动，重点排查行为回归和遗漏的边界情况。只报告问题，不修改文件。',
          '按影响排序，附文件位置、复现步骤和修复建议。',
        ],
        [
          '修复缺陷',
          '复现以下问题，找出根因并做最小修复。问题描述：',
          '补充回归测试，说明修复前后的结果和未覆盖的风险。',
        ],
        [
          '补充测试',
          '检查下列功能的测试覆盖情况，并补充关键路径与异常场景。功能：',
          '列出新增用例、执行命令和实际测试结果。',
        ],
        [
          '编写文档',
          '根据现有代码编写以下功能的使用说明。功能：',
          '包含前置条件、可运行示例和常见错误处理方法。',
        ],
      ]
    : [
        [
          'Code review',
          'Review current changes for regressions and missing edge cases. Report findings without editing files.',
          'Order findings by impact and include file locations, reproduction steps and suggested fixes.',
        ],
        [
          'Fix a bug',
          'Reproduce the following problem, identify the cause and make a minimal fix. Problem:',
          'Add a regression test and report before and after results and remaining risks.',
        ],
        [
          'Add tests',
          'Check coverage and add tests for key paths and errors. Feature:',
          'List new cases, commands and observed results.',
        ],
        [
          'Write documentation',
          'Document this feature based on its implementation. Feature:',
          'Include prerequisites, a runnable example and troubleshooting steps.',
        ],
      ];
}
