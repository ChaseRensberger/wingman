import { expect, test } from "bun:test";
import { runInNewContext } from "node:vm";
import {
  getTheme,
  normalizeColorMode,
  resolveColorMode,
  themes,
} from "@wingman/core/themes/registry";
import { createServer, type ProxyOptions, type UserConfig } from "vite";

import config from "./vite.config";

test("Rensberger is the fallback and existing console theme IDs keep their palettes", () => {
  expect(getTheme(null).id).toBe("rensberger");
  expect(getTheme("unknown").id).toBe("rensberger");
  for (const id of ["default", "gruvbox", "dracula", "nord", "rose-pine"]) {
    expect(getTheme(id).id).toBe(id);
  }
  expect(getTheme("default").label).toBe("WingTheme");
  expect(resolveColorMode(getTheme("dracula"), "system", "light")).toBe("dark");
});

test("the console applies the provider's theme and resolved mode before React starts", async () => {
  const vite = await createServer({
    configFile: false,
    plugins: config.plugins?.filter(
      (plugin) => plugin && "name" in plugin && plugin.name === "theme-modes",
    ),
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true },
  });
  try {
    const source = await Bun.file(new URL("./index.html", import.meta.url)).text();
    const html = await vite.transformIndexHtml("/index.html", source);
    const script = html.match(/<script>([\s\S]*?)<\/script>/)?.[1];
    if (!script) throw new Error("Missing theme initialization script");
    for (const id of [...themes.map((theme) => theme.id), "invalid", "constructor", null]) {
      for (const mode of ["system", "light", "dark", "invalid", null]) {
        for (const system of ["light", "dark"] as const) {
          const dataset = {};
          const storage = new Map([
            ["wingman-theme", id],
            ["wingman-theme-mode", mode],
          ]);
          runInNewContext(script, {
            document: { documentElement: { dataset } },
            localStorage: { getItem: (key: string) => storage.get(key) },
            matchMedia: () => ({ matches: system === "dark" }),
          });
          const theme = getTheme(id);
          expect(dataset).toEqual({
            theme: theme.id,
            mode: resolveColorMode(theme, normalizeColorMode(mode, "system"), system),
          });
        }
      }
    }
  } finally {
    await vite.close();
  }
});

test.each([
  { path: "/actions", data: [{ id: "compaction.compact", command: "compact" }] },
  { path: "/tools", data: { tools: [{ name: "read", directory_scoped: true, source: "native" }] } },
])("proxies $path outside the Console base path", async ({ path, data }) => {
  const consoleConfig = config as UserConfig;
  const proxy = consoleConfig.server?.proxy?.[path];
  expect(proxy).toBeDefined();
  expect(proxy).toEqual(consoleConfig.server?.proxy?.["/sessions"]);

  const requests: string[] = [];
  const daemon = Bun.serve({
    hostname: "127.0.0.1",
    port: 0,
    fetch(request) {
      expect(request.headers.get("Authorization")).toBe("Basic dGVzdDpzZWNyZXQ=");
      requests.push(`${request.method} ${new URL(request.url).pathname}`);
      return Response.json(data);
    },
  });

  const vite = await createServer({
    configFile: false,
    base: consoleConfig.base,
    optimizeDeps: { noDiscovery: true, include: [] },
    server: {
      host: "127.0.0.1",
      port: 0,
      watch: null,
      ws: false,
      proxy: {
        [path]: {
          ...(proxy as ProxyOptions),
          target: daemon.url.origin,
          headers: {},
        },
      },
    },
  });

  try {
    await vite.listen();
    const response = await fetch(new URL(path, vite.resolvedUrls!.local[0]), {
      headers: { Authorization: "Basic dGVzdDpzZWNyZXQ=" },
    });
    expect(response.status).toBe(200);
    expect(await response.json()).toEqual(data);
    expect(requests).toEqual([`GET ${path}`]);
  } finally {
    await vite.close();
    await daemon.stop(true);
  }
});

test("serves dotted provider routes through the Vite Console origin", async () => {
  const vite = await createServer({
    configFile: false,
    base: (config as UserConfig).base,
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { host: "127.0.0.1", port: 0, watch: null, ws: false },
  });
  try {
    await vite.listen();
    const response = await fetch(
      new URL("/console/providers/ollama.local", vite.resolvedUrls!.local[0]),
      {
        headers: { Accept: "text/html" },
      },
    );
    expect(response.status).toBe(200);
    expect(response.headers.get("Content-Type")).toContain("text/html");
    expect(await response.text()).toContain("<title>Wingman</title>");
  } finally {
    await vite.close();
  }
});
