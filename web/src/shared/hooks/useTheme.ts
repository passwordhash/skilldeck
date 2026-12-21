import { useCallback, useEffect, useState } from "react";
import { THEME_MODES, THEME_STORAGE_KEY } from "@/config/workbench.config";
import type { ThemeMode } from "@/config/workbench.config";

function resolveInitialTheme(): ThemeMode {
  const stored = window.localStorage.getItem(THEME_STORAGE_KEY);
  if (stored === THEME_MODES.DARK || stored === THEME_MODES.LIGHT) {
    return stored;
  }
  const prefersDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  return prefersDark ? THEME_MODES.DARK : THEME_MODES.LIGHT;
}

export function useTheme(): { theme: ThemeMode; toggleTheme: () => void } {
  const [theme, setTheme] = useState<ThemeMode>(resolveInitialTheme);

  useEffect(() => {
    const root = document.documentElement;
    if (theme === THEME_MODES.DARK) {
      root.classList.add("dark");
    } else {
      root.classList.remove("dark");
    }
  }, [theme]);

  useEffect(() => {
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const handleChange = (event: MediaQueryListEvent): void => {
      const stored = window.localStorage.getItem(THEME_STORAGE_KEY);
      if (!stored) {
        setTheme(event.matches ? THEME_MODES.DARK : THEME_MODES.LIGHT);
      }
    };
    media.addEventListener("change", handleChange);
    return () => {
      media.removeEventListener("change", handleChange);
    };
  }, []);

  const toggleTheme = useCallback((): void => {
    setTheme((prev) => {
      const next =
        prev === THEME_MODES.DARK ? THEME_MODES.LIGHT : THEME_MODES.DARK;
      window.localStorage.setItem(THEME_STORAGE_KEY, next);
      return next;
    });
  }, []);

  return { theme, toggleTheme };
}
