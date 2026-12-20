import { useState } from 'react';
import { dictionaries, initialLocale, saveLocale, type Locale } from './i18n';

export function usePreferences() {
  const [locale, setLocale] = useState<Locale>(initialLocale);
  const [theme, setTheme] = useState<'light' | 'dark'>(() =>
    typeof document !== 'undefined' && document.documentElement.classList.contains('dark')
      ? 'dark'
      : 'light'
  );
  const t = dictionaries[locale];
  const toggleLocale = () => {
    const next: Locale = locale === 'zh-CN' ? 'en' : 'zh-CN';
    setLocale(next);
    saveLocale(next);
  };

  const toggleTheme = () => {
    setTheme((prev) => {
      const next = prev === 'dark' ? 'light' : 'dark';
      document.documentElement.classList.toggle('dark', next === 'dark');
      try {
        window.localStorage.setItem('workstave.theme', next);
      } catch {
        // ignore storage errors
      }
      return next;
    });
  };

  return { locale, theme, t, toggleTheme, toggleLocale };
}
