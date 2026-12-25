import { createContext, useContext } from "react";

import { type ColorMode, type ResolvedColorMode, type Theme, type ThemeID } from "#themes/registry";

type ThemeProviderState = {
  theme: Theme;
  colorMode: ColorMode;
  resolvedColorMode: ResolvedColorMode;
  setTheme: (theme: ThemeID) => void;
  setColorMode: (mode: ColorMode) => void;
};

export const ThemeProviderContext = createContext<ThemeProviderState | null>(null);

export function useTheme() {
  const context = useContext(ThemeProviderContext);

  if (!context) throw new Error("useTheme must be used within a ThemeProvider");

  return context;
}
