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

export function useOptIn(key: string) {
  const [enabled, setEnabled] = useState(() => {
    try {
      return localStorage.getItem(key) === 'true';
    } catch {
      return false;
    }
  });
  const [temporary, setTemporary] = useState(false);
  return {
    enabled,
    temporary,
    change(value: boolean) {
      setEnabled(value);
      try {
        localStorage.setItem(key, String(value));
        setTemporary(false);
      } catch {
        setTemporary(true);
      }
    },
  };
}
