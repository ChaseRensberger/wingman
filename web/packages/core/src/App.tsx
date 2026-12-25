import { useState } from "react";
import { IconContext } from "@phosphor-icons/react";
import { NativeSelect } from "#components/core/native-select";
import { showcases } from "./showcases/registry";

export default function App() {
  const [mode, setMode] = useState("system");

  function previewMode(value: string) {
    setMode(value);
    if (value === "system") delete document.documentElement.dataset.mode;
    else document.documentElement.dataset.mode = value;
  }

  return (
    <IconContext.Provider value={{ "aria-hidden": true, size: 16, weight: "regular" }}>
      <a
        href="#content"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:bg-popover focus:p-3"
      >
        Skip to components
      </a>
      <header className="sticky top-0 z-20 border-b bg-background supports-backdrop-filter:bg-background/82 supports-backdrop-filter:backdrop-blur-[12px]">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-8">
          <h1 className="text-sm font-medium">Rensberger · React showcase</h1>
          <div className="flex items-center gap-3">
            <NativeSelect
              aria-label="Preview color mode"
              value={mode}
              onChange={(event) => previewMode(event.target.value)}
              className="w-28"
            >
              <option value="system">System</option>
              <option value="light">Light</option>
              <option value="dark">Dark</option>
            </NativeSelect>
          </div>
        </div>
      </header>
      <div className="mx-auto grid max-w-7xl min-w-0 gap-4 px-4 sm:px-8 lg:grid-cols-[12rem_minmax(0,1fr)] lg:gap-10">
        <nav
          aria-label="Component index"
          className="py-4 lg:sticky lg:top-20 lg:max-h-[calc(100dvh-6rem)] lg:self-start lg:overflow-y-auto lg:pr-2"
        >
          <NativeSelect
            aria-label="Jump to component"
            className="lg:hidden"
            defaultValue=""
            onChange={(event) => {
              window.location.hash = event.target.value;
            }}
          >
            <option value="" disabled>
              Components
            </option>
            {showcases.map(({ id, label }) => (
              <option key={id} value={id}>
                {label}
              </option>
            ))}
          </NativeSelect>
          <div className="hidden lg:block">
            <p className="py-2 font-medium">Components</p>
            <ul className="grid grid-cols-1">
              {showcases.map(({ id, label }) => (
                <li key={id}>
                  <a
                    className="block rounded-sm px-1 py-1.5 text-xs text-muted-foreground hover:bg-muted hover:text-foreground"
                    href={`#${id}`}
                  >
                    {label}
                  </a>
                </li>
              ))}
            </ul>
          </div>
        </nav>
        <main id="content" tabIndex={-1} className="min-w-0 divide-y divide-border pb-16">
          {showcases.map(({ id, component: Showcase }) => (
            <div key={id} id={id} className="min-w-0 scroll-mt-24">
              <Showcase />
            </div>
          ))}
        </main>
      </div>
    </IconContext.Provider>
  );
}
