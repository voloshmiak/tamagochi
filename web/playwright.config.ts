import { defineConfig, devices } from "@playwright/test";

const web = "http://localhost:4173";
const api = "http://localhost:8080";

export default defineConfig({
  testDir: "e2e",
  testIgnore: "**/demo/**",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: true,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: web,
    locale: "uk-UA",
    timezoneId: "Europe/Kyiv",
    trace: "retain-on-failure",
  },
  projects: [
    {
      name: "demo",
      testDir: "e2e/demo",
      testIgnore: [],
      outputDir: "demo-video",
      use: {
        ...devices["Desktop Chrome"],
        viewport: { width: 1280, height: 800 },
        video: { mode: "on", size: { width: 1280, height: 800 } },
        launchOptions: { slowMo: 150 },
      },
    },
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "firefox", use: { ...devices["Desktop Firefox"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
    { name: "mobile-safari", use: { ...devices["iPhone 14"] } },
    { name: "mobile-chrome", use: { ...devices["Pixel 7"] } },
    {
      name: "chrome",
      use: { ...devices["Desktop Chrome"], channel: "chrome" },
    },
    { name: "msedge", use: { ...devices["Desktop Edge"], channel: "msedge" } },
    { name: "moz-firefox", use: { ...devices["Desktop Firefox"], channel: "moz-firefox" } },
  ],
  webServer: [
    {
      command: "go run ./cmd/api",
      cwd: "..",
      url: `${api}/healthz`,
      reuseExistingServer: !process.env.CI,
      timeout: 180_000,
      env: {
        APP_ENV: "dev",
        HTTP_ADDR: ":8080",
        API_METRICS_ADDR: ":9191",
        PUBLIC_URL: web,
        RATE_LIMIT_PER_MINUTE: "100000",
      },
    },
    {
      command: "npm run build && npx vite preview --port 4173 --strictPort",
      url: web,
      reuseExistingServer: !process.env.CI,
      timeout: 180_000,
    },
  ],
});
