import { create } from 'zustand';

export type ColorScheme = 'system' | 'light' | 'dark';

interface ThemeState {
  colorScheme: ColorScheme;
  setColorScheme: (scheme: ColorScheme) => void;
}

function readInitialColorScheme(): ColorScheme {
  try {
    const v = localStorage.getItem('color-scheme');
    if (v === 'light' || v === 'dark') return v;
  } catch { }
  return 'system';
}

function applyThemeToDOM(colorScheme: ColorScheme) {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  if (meta) {
    meta.content = colorScheme === 'system' ? 'light dark' : colorScheme;
  }
}

export const useThemeStore = create<ThemeState>((set) => {
  const initialScheme = readInitialColorScheme();
  applyThemeToDOM(initialScheme);

  if (typeof window !== 'undefined') {
    window.addEventListener('storage', (e) => {
      if (e.key === 'color-scheme') {
        const nextScheme = readInitialColorScheme();
        applyThemeToDOM(nextScheme);
        set({ colorScheme: nextScheme });
      }
    });
  }

  return {
    colorScheme: initialScheme,

    setColorScheme: (colorScheme) => {
      try {
        if (colorScheme === 'system') {
          localStorage.removeItem('color-scheme');
        } else {
          localStorage.setItem('color-scheme', colorScheme);
        }
      } catch { }
      applyThemeToDOM(colorScheme);
      set({ colorScheme });
    },
  };
});
