import { useLayoutEffect, useState, useSyncExternalStore } from "react";
import {
  getTheme,
  normalizeColorMode,
  resolveColorMode,
  type ColorMode,
  type ThemeID,
} from "#themes/registry";
import { ThemeProviderContext } from "#components/theme-context";

export type { ColorMode, ResolvedColorMode, Theme, ThemeID } from "#themes/registry";

type ThemeProviderProps = {
  children: React.ReactNode;
  defaultTheme?: ThemeID;
  fixedTheme?: ThemeID;
  defaultColorMode?: ColorMode;
  storageKey?: string;
};

function preference(key: string) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function remember(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    return;
  }
}

const query = "(prefers-color-scheme: dark)";

function subscribe(update: () => void) {
  const media = window.matchMedia(query);
  media.addEventListener("change", update);
  return () => media.removeEventListener("change", update);
}

function getSystemMode() {
  return window.matchMedia(query).matches ? "dark" : "light";
}

export function ThemeProvider({
  children,
  defaultTheme = "rensberger",
  fixedTheme,
  defaultColorMode = "system",
  storageKey = "wingman-theme",
}: ThemeProviderProps) {
  const [selectedTheme, setThemeState] = useState(() =>
    getTheme(preference(storageKey) ?? defaultTheme),
  );
  const theme = fixedTheme ? getTheme(fixedTheme) : selectedTheme;
  const [colorMode, setColorModeState] = useState<ColorMode>(() =>
    normalizeColorMode(preference(`${storageKey}-mode`), defaultColorMode),
  );
  const systemMode = useSyncExternalStore(subscribe, getSystemMode);
  const resolvedColorMode = resolveColorMode(theme, colorMode, systemMode);

  useLayoutEffect(() => {
    const root = window.document.documentElement;
    root.dataset.theme = theme.id;
    root.dataset.mode = resolvedColorMode;
  }, [resolvedColorMode, theme]);

  const value = {
    theme,
    colorMode,
    resolvedColorMode,
    setTheme: (id: ThemeID) => {
      if (fixedTheme) return;
      const nextTheme = getTheme(id);
      setThemeState(nextTheme);
      remember(storageKey, nextTheme.id);
    },
    setColorMode: (mode: ColorMode) => {
      setColorModeState(mode);
      remember(`${storageKey}-mode`, mode);
    },
  };

  return <ThemeProviderContext value={value}>{children}</ThemeProviderContext>;
}
