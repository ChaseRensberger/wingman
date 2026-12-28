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
    let lists = 0;
    page.on("request", request => {
      if (request.url() === `${origin}/sessions` && request.method() === "GET") lists++;
    });
    const changes = page.waitForResponse(`${origin}/events`);
    await page.goto(`${origin}/app/`);
    assert.equal((await changes).status(), 200);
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
    const background = await fetch(`${origin}/sessions`, {
      method: "POST", headers: { ...headers, "Content-Type": "application/json" },
      body: JSON.stringify({ title: "Created elsewhere" }),
    });
    assert.equal(background.status, 201);
    await page.waitForFunction(() => document.body.innerText.includes("Created elsewhere"));
    const idle = lists;
    await delay(2500);
    assert.equal(lists, idle, "idle client polled session list");
    const remote = await background.json();
    const rename = await fetch(`${origin}/sessions/${remote.id}/rename`, {
      method: "POST", headers: { ...headers, "Content-Type": "application/json" },
      body: JSON.stringify({ title: "Renamed elsewhere", expected_version: remote.version }),
    });
    assert.equal(rename.status, 200);
    await page.waitForFunction(() => document.body.innerText.includes("Renamed elsewhere"));
    const recovery = await browser.newPage({
      httpCredentials: { username: "wingman", password }, serviceWorkers: "block",
    });
    let attempts = 0;
    let release;
    const resume = new Promise(resolve => { release = resolve; });
    await recovery.route(`${origin}/events`, async route => {
      if (++attempts === 1) {
        return route.fulfill({ contentType: "text/event-stream", body: 'data: {"type":"sync.ready"}\n\n' });
      }
      await resume;
      return route.continue();
    });
    const retry = recovery.waitForRequest(r => r.url() === `${origin}/events` && attempts === 1);
    await recovery.goto(`${origin}/app/sessions/${remote.id}`);
    await retry;
    await recovery.waitForFunction(() => document.body.innerText.includes("Renamed elsewhere"));
    const removed = await fetch(`${origin}/sessions/${remote.id}?expected_version=${(await rename.json()).version}`, {
      method: "DELETE", headers,
    });
    assert.equal(removed.status, 200);
    await page.waitForFunction(() => !document.body.innerText.includes("Renamed elsewhere"));
    release();
    await recovery.waitForURL(`${origin}/app/`);
    await recovery.waitForFunction(() => !document.body.innerText.includes("Renamed elsewhere"));
    await recovery.close();
    for (const blocked of [false, true]) {
      const context = await browser.newContext({
        httpCredentials: { username: "wingman", password }, serviceWorkers: "block",
      });
      const chat = await context.newPage();
      chat.on("pageerror", error => errors.push(error.message));
      if (blocked) {
        await chat.addInitScript(() => Object.defineProperty(window, "localStorage", {
          get() { throw new DOMException("Blocked", "SecurityError"); },
        }));
      }
      await chat.route(`${origin}/agents`, route => route.fulfill({
        json: [{ id: "test", name: "Test agent", model_ref: "test/model" }],
      }));
      const endpoint = `${origin}/sessions/${id}/message`;
      const key = `wingman-draft:${id}`;
      const other = await context.newPage();
      await other.goto(`${origin}/health`);
      await chat.route(endpoint, async route => {
        if (!blocked) {
          await other.evaluate(key => localStorage.setItem(key, JSON.stringify({ text: "Newer edit" })), key);
        }
        await route.fulfill({ json: { run_id: "test-run" } });
      });
      await chat.goto(`${origin}/app/sessions/${id}`);
      await chat.waitForFunction(() => document.body.innerText.includes("Test agent"));
      await chat.keyboard.type("Send without a provider");
      const sent = chat.waitForRequest(endpoint);
      await chat.keyboard.press("Enter");
      assert.equal((await sent).postDataJSON().message, "Send without a provider");
      await chat.waitForFunction(() => document.querySelector("textarea")?.value === "");
      if (!blocked) {
        assert.equal(await other.evaluate(key => JSON.parse(localStorage.getItem(key)).text, key), "Newer edit");
      }
      await context.close();
    }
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
