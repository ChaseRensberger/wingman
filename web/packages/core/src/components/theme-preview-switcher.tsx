import { DesktopIcon, MoonIcon, SunIcon } from "@phosphor-icons/react";

import { Card, CardContent, CardHeader, CardTitle } from "#components/core/card";
import { RadioGroup, RadioGroupItem } from "#components/core/radio-group";
import { useTheme } from "#components/theme-context";
import { type ColorMode } from "#components/theme-provider";
import { supportsColorMode, themes } from "#themes/registry";
import { FieldLabel } from "#components/core/field";
import { cn } from "#lib/utils";

const colorModeOptions = [
  { value: "light", label: "Light", icon: SunIcon },
  { value: "dark", label: "Dark", icon: MoonIcon },
  { value: "system", label: "System", icon: DesktopIcon },
] as const;

export function ThemePreviewSwitcher() {
  const { theme, colorMode, resolvedColorMode, setColorMode, setTheme } = useTheme();

  const displayedMode = supportsColorMode(theme, colorMode) ? colorMode : resolvedColorMode;
  return (
    <div className="space-y-4">
      <Card size="sm">
        <CardHeader>
          <CardTitle>Color mode</CardTitle>
        </CardHeader>
        <CardContent>
          <RadioGroup
            aria-label="Color mode"
            value={displayedMode}
            onValueChange={(value) => setColorMode(value as ColorMode)}
            className="flex-row flex-wrap"
          >
            {colorModeOptions.map((option) => {
              const Icon = option.icon;
              const active = displayedMode === option.value;
              const available = supportsColorMode(theme, option.value);

              return (
                <FieldLabel
                  htmlFor={`mode-${option.value}`}
                  key={option.value}
                  className={cn(
                    "min-h-9 gap-1.5 rounded-sm border px-2.5 py-2 transition-colors pointer-coarse:min-h-11",
                    available ? "cursor-pointer" : "cursor-not-allowed opacity-50",
                    active
                      ? "border-link bg-accent text-accent-foreground"
                      : "border-input hover:bg-muted",
                  )}
                >
                  <RadioGroupItem
                    id={`mode-${option.value}`}
                    value={option.value}
                    disabled={!available}
                  />
                  <Icon className="size-4" />
                  <span>{option.label}</span>
                </FieldLabel>
              );
            })}
          </RadioGroup>
        </CardContent>
      </Card>
      <Card size="sm">
        <CardHeader>
          <CardTitle>Theme</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <RadioGroup
            aria-label="Theme"
            value={theme.id}
            onValueChange={(value) => setTheme(value)}
            className="grid max-w-2xl gap-2 sm:grid-cols-3"
          >
            {themes.map((option) => {
              const active = theme.id === option.id;
              const previewMode = option.modes.includes(resolvedColorMode)
                ? resolvedColorMode
                : option.modes[0];

              return (
                <FieldLabel
                  htmlFor={`theme-${option.id}`}
                  key={option.id}
                  className={cn(
                    "w-full cursor-pointer flex-col items-stretch rounded-sm border p-3 transition-colors",
                    active ? "border-link bg-accent" : "border-input hover:bg-muted",
                  )}
                >
                  <span
                    data-preview=""
                    aria-hidden="true"
                    data-theme={option.id}
                    data-mode={previewMode}
                    className="flex overflow-hidden rounded-sm border"
                  >
                    <span className="h-7 flex-1 bg-background" />
                    <span className="h-7 flex-1 bg-card" />
                    <span className="h-7 flex-1 bg-primary" />
                    <span className="h-7 flex-1 bg-destructive" />
                  </span>
                  <span className="flex items-center gap-2 text-sm font-medium">
                    <RadioGroupItem id={`theme-${option.id}`} value={option.id} />
                    {option.label}
                    {option.modes.length === 1 && (
                      <span className="text-xs font-normal text-muted-foreground">Dark</span>
                    )}
                  </span>
                </FieldLabel>
              );
            })}
          </RadioGroup>
        </CardContent>
      </Card>
    </div>
  );
}
