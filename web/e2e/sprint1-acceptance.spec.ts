import { expect, test, type Page } from "@playwright/test";
import { createPet, password, petName, register, stat, watchErrors } from "./helpers";

const actions = ["Погодувати", "Погратися", "Викупати", "Вкласти спати"] as const;
const statNames = ["Ситість", "Щастя", "Енергія", "Чистота"] as const;

const food = (items: Record<string, number>) => (items.apple ?? 0) + (items.fish ?? 0);

async function inventory(page: Page) {
  const res = await page.request.get("/api/v1/inventory");
  expect(res.status()).toBe(200);
  return (await res.json()).items as Record<string, number>;
}

test.describe("Sprint 1 acceptance", () => {
  test("FR-AUTH-01, FR-AUTH-03, SCRUM-33: register, log out, log in and see server errors", async ({ page }) => {
    const errors = watchErrors(page);
    const player = await register(page);
    await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeVisible();

    await page.getByRole("button", { name: "Вийти" }).click();
    await expect(page.getByRole("heading", { name: "Ласкаво просимо" })).toBeVisible();

    await page.getByPlaceholder("Email").pressSequentially(player.email);
    await page.getByPlaceholder("Пароль").pressSequentially("wrong password 1");
    await page.getByRole("button", { name: "Увійти", exact: true }).click();
    await expect(page.getByRole("alert")).toHaveText("Невірний email або пароль.");

    await page.getByPlaceholder("Пароль").clear();
    await page.getByPlaceholder("Пароль").pressSequentially(password);
    await page.getByRole("button", { name: "Увійти", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeVisible();
    expect(errors.filter((e) => !e.includes("/api/v1/ws"))).toEqual([]);
  });

  test("NFR-SEC-03: tokens live in HttpOnly SameSite=Strict cookies with short lifetimes", async ({ page }) => {
    const player = await register(page);
    await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeVisible();
    expect(await page.evaluate(() => document.cookie)).not.toContain("token");

    const res = await page.request.post("/api/v1/auth/login", { data: { email: player.email, password } });
    expect(res.status()).toBe(200);
    const cookies = res
      .headersArray()
      .filter((h) => h.name.toLowerCase() === "set-cookie")
      .map((h) => h.value);
    const access = cookies.find((c) => c.startsWith("access_token="));
    const refresh = cookies.find((c) => c.startsWith("refresh_token="));
    expect(access).toBeDefined();
    expect(refresh).toBeDefined();
    for (const c of [access!, refresh!]) {
      expect(c).toMatch(/;\s*HttpOnly/i);
      expect(c).toMatch(/;\s*SameSite=Strict/i);
    }
    expect(refresh).toMatch(/;\s*Path=\/api\/v1\/auth/);
    const lifetime = (c: string) => (Date.parse(/Expires=([^;]+)/i.exec(c)![1]) - Date.now()) / 1000;
    expect(lifetime(access!)).toBeLessThanOrEqual(15 * 60 + 5);
    expect(lifetime(refresh!)).toBeLessThanOrEqual(30 * 24 * 3600 + 5);
  });

  test("FR-PET-01: one pet per player, the server rejects a bad name", async ({ page }) => {
    await register(page);
    await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeVisible();

    for (const name of ["A", "x".repeat(21)]) {
      const res = await page.request.post("/api/v1/pets", { data: { name, appearance: "cat" } });
      expect(res.status(), `name of ${name.length} characters`).toBe(400);
    }

    await createPet(page, petName("Мурчик", "Murchyk"));
    const again = await page.request.post("/api/v1/pets", { data: { name: "Другий", appearance: "cat" } });
    expect(again.status()).toBe(409);
  });

  test("FR-PET-02, FR-PET-06, SCRUM-38: the pet screen shows stats, stage, inventory and actions", async ({ page }) => {
    await register(page);
    await createPet(page, petName("Мурчик", "Murchyk"));
    for (const name of statNames) {
      const value = await stat(page, name);
      expect(value, name).toBeGreaterThanOrEqual(0);
      expect(value, name).toBeLessThanOrEqual(100);
    }
    await expect(page.getByText(/Кіт · (яйце|малюк|дитинча|підліток|дорослий)/)).toBeVisible();
    await expect(page.getByText("Яблуко")).toBeAttached();
    for (const action of actions) await expect(page.getByRole("button", { name: new RegExp(action) })).toBeEnabled();
  });

  test("FR-PET-03, FR-PET-05: each care action changes stats on the server and then waits for its cooldown", async ({
    page,
  }) => {
    await register(page);
    await createPet(page, petName("Мурчик", "Murchyk"));

    const foodBefore = food(await inventory(page));
    const energy = await stat(page, "Енергія");
    await page.getByRole("button", { name: /Погратися/ }).click();
    await expect.poll(() => stat(page, "Енергія")).toBeLessThan(energy);

    const satiety = await stat(page, "Ситість");
    await page.getByRole("button", { name: /Погодувати/ }).click();
    await expect.poll(() => stat(page, "Ситість")).toBeGreaterThan(satiety);
    expect(food(await inventory(page))).toBe(foodBefore - 1);

    const cleanliness = await stat(page, "Чистота");
    await page.getByRole("button", { name: /Викупати/ }).click();
    await expect.poll(() => stat(page, "Чистота")).toBeGreaterThan(cleanliness);

    await page.getByRole("button", { name: /Вкласти спати/ }).click();
    await expect(page.getByRole("button", { name: /Вкласти спати/ })).toBeDisabled();

    for (const action of actions) {
      const button = page.getByRole("button", { name: new RegExp(action) });
      await expect(button).toBeDisabled();
      await expect(button).toContainText(/\(ще \d+ с\)/);
    }

    const res = await page.request.post("/api/v1/pets/me/actions", { data: { action: "feed" } });
    expect(res.status()).toBe(429);
    const wait = Number(res.headers()["retry-after"]);
    expect(wait).toBeGreaterThan(240);
    expect(wait).toBeLessThanOrEqual(300);
  });

  test("FR-PET-07: animations follow prefers-reduced-motion", async ({ page }) => {
    test.skip(test.info().project.name === "moz-firefox", "WebDriver BiDi cannot reset the emulated media");
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");
    await expect(page.locator("html")).toHaveAttribute("data-motion", "reduce");
    await page.emulateMedia({ reducedMotion: "no-preference" });
    await expect(page.locator("html")).toHaveAttribute("data-motion", "full");
  });

  test("the pet survives a reload and a new login", async ({ page }) => {
    const player = await register(page);
    await createPet(page, petName("Мурчик", "Murchyk"));
    await page.getByRole("button", { name: /Погодувати/ }).click();
    const satiety = await stat(page, "Ситість");
    await page.getByRole("button", { name: "Вийти" }).click();
    await page.getByPlaceholder("Email").pressSequentially(player.email);
    await page.getByPlaceholder("Пароль").pressSequentially(password);
    await page.getByRole("button", { name: "Увійти", exact: true }).click();
    await expect(page.getByText(petName("Мурчик", "Murchyk")).first()).toBeVisible();
    expect(await stat(page, "Ситість")).toBeGreaterThanOrEqual(satiety - 1);
    await expect(page.getByRole("button", { name: /Погодувати/ })).toBeDisabled();
  });
});
