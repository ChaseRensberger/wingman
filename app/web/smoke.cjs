const assert = require("node:assert/strict");
const { spawn } = require("node:child_process");
const { randomUUID } = require("node:crypto");
const { mkdtemp, rm } = require("node:fs/promises");
const { tmpdir } = require("node:os");
const { join } = require("node:path");
const { setTimeout: delay } = require("node:timers/promises");
const { chromium } = require("playwright-core");

async function smoke() {
  const home = await mkdtemp(join(tmpdir(), "wingman-browser-"));
  const port = 30000 + Math.floor(Math.random() * 20000);
  const origin = `http://127.0.0.1:${port}`;
  const password = randomUUID();
  const daemon = spawn(process.argv[2], [
    "serve", "--no-plugins", "--host", "127.0.0.1", "--port", String(port),
    "--db", join(home, "wingman.db"),
  ], {
    env: { PATH: process.env.PATH, HOME: home, WINGMAN_PASSWORD: password },
    stdio: ["ignore", "ignore", "inherit"],
  });
  let browser;
  try {
    const headers = { Authorization: `Basic ${Buffer.from(`wingman:${password}`).toString("base64")}` };
    for (let attempt = 0; attempt < 100; attempt++) {
      assert.equal(daemon.exitCode, null);
      if ((await fetch(`${origin}/ready`, { headers }).catch(() => null))?.ok) break;
      await delay(100);
    }
    const session = await fetch(`${origin}/sessions`, {
      method: "POST", headers: { ...headers, "Content-Type": "application/json" },
      body: JSON.stringify({ title: "Browser verification" }),
    });
    assert.equal(session.status, 201);
    const { id } = await session.json();
    browser = await chromium.launch({
      executablePath: process.env.CHROME_BIN, args: ["--disable-gpu"],
    });
    const page = await browser.newPage({
      httpCredentials: { username: "wingman", password },
      viewport: { width: 1100, height: 710 },
    });
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    await page.goto(`${origin}/app/`);
    await page.waitForFunction(() => document.body.innerText.includes("Browser verification"));
    await page.mouse.click(470, 330);
    await page.keyboard.type("Saved in browser");
    await page.waitForFunction(() => localStorage.getItem("wingman-draft:new:")?.includes("Saved in browser"));
    const stream = page.waitForResponse(r => r.url().includes(`/sessions/${id}/events?`));
    await page.mouse.click(93, 254);
    await page.waitForURL(`${origin}/app/sessions/${id}`);
    assert.equal((await stream).status(), 200);
    await page.goBack();
    await page.waitForFunction(() => document.querySelector("textarea")?.value === "Saved in browser");
    await page.goForward();
    await page.waitForURL(`${origin}/app/sessions/${id}`);
    await page.evaluate(async () => { await navigator.serviceWorker.ready; });
    await page.setViewportSize({ width: 375, height: 730 });
    await page.reload();
    await page.waitForFunction(() => document.body.innerText.includes("Browser verification"));
    await page.context().setOffline(true);
    await page.reload();
    await page.waitForSelector("canvas");
    assert.deepEqual(errors, []);
  } finally {
    await browser?.close();
    if (daemon.exitCode === null && daemon.kill()) {
      await new Promise(resolve => daemon.once("exit", resolve));
    }
    await rm(home, { recursive: true, force: true });
  }
}

smoke().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
