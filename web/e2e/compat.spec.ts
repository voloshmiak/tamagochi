import { expect, test, type Page } from "@playwright/test";

function watchErrors(page: Page) {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
  page.on("console", (m) => {
    if (m.type() === "error" && !/status of 40[14]/.test(m.text())) errors.push(`console: ${m.text()}`);
  });
  return errors;
}

async function register(page: Page) {
  const id = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
  await page.goto("/");
  await page
    .getByRole("button", { name: /Зареєструватися$/ })
    .first()
    .click();
  await page.getByPlaceholder("Email").pressSequentially(`e2e-${id}@test.local`);
  await page.getByPlaceholder("Пароль").pressSequentially("correct horse battery");
  await page.getByPlaceholder("Нікнейм").pressSequentially(`e2e${id}`.slice(0, 20));
  await page.getByRole("button", { name: "Зареєструватися", exact: true }).click();
}

const petName = (cyrillic: string, latin: string) => (test.info().project.name === "moz-firefox" ? latin : cyrillic);

const stat = (page: Page, name: string) =>
  page.getByRole("progressbar", { name }).getAttribute("aria-valuenow").then(Number);

test("register, create a pet and take care of it", async ({ page }, info) => {
  const errors = watchErrors(page);
  await page.addInitScript(() => {
    const Native = window.WebSocket;
    const opened: string[] = [];
    Object.assign(window, { openedSockets: opened });
    window.WebSocket = class extends Native {
      constructor(url: string | URL, protocols?: string | string[]) {
        super(url, protocols);
        this.addEventListener("open", () => opened.push(String(url)));
      }
    };
  });

  await register(page);
  await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeVisible();
  await page.getByPlaceholder("Ім'я улюбленця").pressSequentially(petName("Мурчик", "Murchyk"));
  await page.getByRole("button", { name: "Створити улюбленця" }).click();

  const play = page.getByRole("button", { name: /Погратися/ });
  const feed = page.getByRole("button", { name: /Погодувати/ });
  await expect(play).toBeEnabled();
  await expect(page.getByText(petName("Мурчик", "Murchyk")).first()).toBeVisible();

  const energy = await stat(page, "Енергія");
  await play.click();
  await expect(play).toBeDisabled();
  await expect.poll(() => stat(page, "Енергія")).toBeLessThan(energy);

  const satiety = await stat(page, "Ситість");
  await feed.click();
  await expect(feed).toBeDisabled();
  await expect.poll(() => stat(page, "Ситість")).toBeGreaterThan(satiety);

  await expect
    .poll(() => page.evaluate(() => (window as unknown as { openedSockets: string[] }).openedSockets))
    .toContainEqual(expect.stringMatching(/\/api\/v1\/ws$/));

  await page.reload();
  await expect(page.getByText(petName("Мурчик", "Murchyk")).first()).toBeVisible();
  await expect(feed).toBeDisabled();

  expect(errors, `${info.project.name}: errors in the console`).toEqual([]);
});

test("styles and browser APIs the app relies on are available", async ({ page }) => {
  await page.goto("/");
  const support = await page.evaluate(() => ({
    oklch: CSS.supports("color", "oklch(70% 0.1 30)"),
    colorMix: CSS.supports("color", "color-mix(in oklab, red, blue)"),
    property: typeof CSS.registerProperty === "function",
    has: CSS.supports("selector(:has(a))"),
    layers: typeof CSSLayerBlockRule !== "undefined",
    websocket: typeof WebSocket === "function",
    matchMedia: typeof window.matchMedia("(prefers-reduced-motion: reduce)").addEventListener === "function",
    randomUUID: typeof crypto.randomUUID === "function",
    intlTimeZone: typeof Intl.DateTimeFormat().resolvedOptions().timeZone === "string",
    syncStore: typeof structuredClone === "function",
  }));
  expect(support).toEqual({
    oklch: true,
    colorMix: true,
    property: true,
    has: true,
    layers: true,
    websocket: true,
    matchMedia: true,
    randomUUID: true,
    intlTimeZone: true,
    syncStore: true,
  });

  const submit = page.getByRole("button", { name: "Увійти", exact: true });
  const bg = await submit.evaluate((el) => getComputedStyle(el).backgroundColor);
  expect(bg).not.toBe("rgba(0, 0, 0, 0)");
  const font = await page.locator("body").evaluate((el) => getComputedStyle(el).fontFamily);
  expect(font).toMatch(/Nunito/i);
});

test("the home screen fits a 360 px wide screen", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 });
  await register(page);
  await page.getByPlaceholder("Ім'я улюбленця").pressSequentially(petName("Бублик", "Bublyk"));
  await page.getByRole("button", { name: "Створити улюбленця" }).click();
  await expect(page.getByRole("button", { name: /Погодувати/ })).toBeVisible();
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow).toBeLessThanOrEqual(0);
});

test.describe("diary", () => {
  test.use({
    serviceWorkers: async ({ browserName }, use) => use(browserName === "webkit" ? "block" : "allow"),
  });

  test("the diary explains when push notifications are unavailable", async ({ page }) => {
    await register(page);
    await page.getByPlaceholder("Ім'я улюбленця").pressSequentially(petName("Пушок", "Pushok"));
    await page.getByRole("button", { name: "Створити улюбленця" }).click();
    await expect(page.getByRole("button", { name: /Погодувати/ })).toBeVisible();
    const supported = await page.evaluate(
      () => "serviceWorker" in navigator && "PushManager" in window && "Notification" in window,
    );
    test.info().annotations.push({ type: "push", description: supported ? "supported" : "unsupported" });
    await page.getByRole("button", { name: "Щоденник та налаштування" }).click();
    await expect(page.getByText("Про що сповіщати")).toBeVisible();
    if (!supported) await expect(page.getByText("Цей браузер не підтримує push-сповіщення")).toBeVisible();
  });
});

test.describe("without a service worker", () => {
  test.use({ serviceWorkers: "block" });

  test("refetching keeps the typed pet name and does not bring back the create form", async ({ page }) => {
    let hold = false;
    let releaseStale!: () => void;
    const staleReleased = new Promise<void>((r) => (releaseStale = r));
    let staleStarted!: () => void;
    const staleInFlight = new Promise<void>((r) => (staleStarted = r));
    await page.route("**/api/v1/pets/me", async (route) => {
      if (!hold) return route.continue();
      hold = false;
      const response = await route.fetch();
      staleStarted();
      await staleReleased;
      await route.fulfill({ response });
    });

    await register(page);
    await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeVisible();
    const name = page.getByPlaceholder("Ім'я улюбленця");
    await name.pressSequentially(petName("Пиріжок", "Pyrizhok"));
    hold = true;
    await expect
      .poll(async () => {
        await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
        return Promise.race([staleInFlight.then(() => true), page.waitForTimeout(300).then(() => false)]);
      })
      .toBe(true);
    await expect(name).toHaveValue(petName("Пиріжок", "Pyrizhok"));
    await page.getByRole("button", { name: "Створити улюбленця" }).click();
    await expect(page.getByRole("button", { name: /Погодувати/ })).toBeVisible();
    releaseStale();
    await page.waitForTimeout(500);
    await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeHidden();
    await expect(page.getByRole("button", { name: /Погодувати/ })).toBeVisible();
  });

  test("refetching the session keeps what was typed into the login form", async ({ page }) => {
    let refetched!: () => void;
    const meRefetched = new Promise<void>((r) => (refetched = r));
    let seen = 0;
    await page.route("**/api/v1/me", async (route) => {
      seen++;
      if (seen > 1) refetched();
      await route.continue();
    });
    await page.goto("/");
    const email = page.getByPlaceholder("Email");
    await email.pressSequentially("someone@test.local");
    await expect
      .poll(async () => {
        await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
        return Promise.race([meRefetched.then(() => true), page.waitForTimeout(300).then(() => false)]);
      })
      .toBe(true);
    await page.waitForTimeout(300);
    await expect(email).toHaveValue("someone@test.local");
  });
});
