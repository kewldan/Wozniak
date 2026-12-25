// Takes the panel screenshots for the documentation: builds the panel with demo
// data, starts it and photographs it in both themes. Needs Google Chrome.
// Set PANEL_URL to use a panel that is already running in the demo mode.
import { spawn, spawnSync } from "node:child_process";
import { cpSync, mkdirSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";

const web = fileURLToPath(new URL("../../web/", import.meta.url));
const out = fileURLToPath(new URL("../src/assets/screens/", import.meta.url));
const run = "/runs/019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61";

const inspector = (job) => ({
  path: "/",
  element: "#inspector",
  prepare: (page) => page.locator("button.journal-row", { hasText: job }).click(),
});

const shots = {
  journal: { path: "/", height: 900 },
  table: { path: "/table", height: 720 },
  job: { path: "/jobs/nightly-backup", height: 1160 },
  run: { path: run, height: 900 },
  machines: { path: "/", element: "#machines" },
  "state-failed": inspector("Синхронизация данных"),
  "state-finish-overdue": inspector("Загрузка снимка базы"),
  "state-start-overdue": inspector("Экспорт отчётов"),
  "state-running": inspector("Обновление кеша"),
  "state-pending": inspector("Дневная сводка"),
  phone: { path: "/", width: 375, height: 760 },
};

function freePort() {
  return new Promise((resolve, reject) => {
    const probe = createServer().once("error", reject);
    probe.listen(0, "127.0.0.1", () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
  });
}

async function startPanel() {
  const env = { ...process.env, NEXT_PUBLIC_API_MODE: "mock", NEXT_TELEMETRY_DISABLED: "1" };
  const build = spawnSync("bun", ["run", "build"], { cwd: web, env, stdio: "inherit" });
  if (build.status !== 0) throw new Error("the panel did not build");
  cpSync(`${web}.next/static`, `${web}.next/standalone/.next/static`, { recursive: true });

  const port = await freePort();
  const server = spawn(process.execPath, ["server.js"], {
    cwd: `${web}.next/standalone`,
    env: { ...env, PORT: String(port), HOSTNAME: "127.0.0.1" },
    stdio: "ignore",
  });
  const url = `http://127.0.0.1:${port}`;
  for (let attempt = 0; attempt < 100; attempt++) {
    if (await fetch(url).then((r) => r.ok, () => false)) return { url, stop: () => server.kill() };
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  server.kill();
  throw new Error("the panel did not start");
}

async function shoot(browser, url, theme) {
  await Promise.all(
    Object.entries(shots).map(async ([name, shot]) => {
      const context = await browser.newContext({
        viewport: { width: shot.width ?? 1280, height: shot.height ?? 900 },
        deviceScaleFactor: 2,
        colorScheme: theme,
        reducedMotion: "reduce",
        locale: "ru-RU",
      });
      const page = await context.newPage();
      await page.goto(url + shot.path);
      await page.locator("h1").first().waitFor();
      await page.waitForLoadState("networkidle");
      // Elements taller than the viewport would catch the off-screen skip link.
      await page.addStyleTag({ content: ".skip-link { display: none }" });
      await shot.prepare?.(page);
      await page.waitForTimeout(500);
      const target = shot.element && !shot.height ? page.locator(shot.element).first() : page;
      await target.screenshot({ path: `${out}${name}-${theme}.png` });
      await context.close();
    }),
  );
}

const panel = process.env.PANEL_URL
  ? { url: process.env.PANEL_URL.replace(/\/$/, ""), stop() {} }
  : await startPanel();
const browser = await chromium.launch({ channel: "chrome" });
try {
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  for (const theme of ["light", "dark"]) await shoot(browser, panel.url, theme);
  console.log(`${Object.keys(shots).length * 2} screenshots in ${out}`);
} finally {
  await browser.close();
  panel.stop();
}
