import { test as base, expect, type Page } from "@playwright/test";

export const test = base.extend({
  context: async ({ context }, use) => {
    await context.route(
      (url) => url.hostname !== "localhost",
      (route) => route.fulfill({ status: 404 }),
    );
    await use(context);
  },
});

export { expect };

export const password = "correct horse battery";

export function watchErrors(page: Page) {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
  page.on("console", (m) => {
    if (m.type() === "error" && !/status of 4\d\d/.test(m.text())) errors.push(`console: ${m.text()}`);
  });
  return errors;
}

export function newPlayer() {
  const id = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
  return { email: `e2e-${id}@test.local`, nickname: `e2e${id}`.slice(0, 20) };
}

export async function register(page: Page, player = newPlayer()) {
  await page.goto("/");
  await page
    .getByRole("button", { name: /Зареєструватися$/ })
    .first()
    .click();
  await page.getByPlaceholder("Email").pressSequentially(player.email);
  await page.getByPlaceholder("Пароль").pressSequentially(password);
  await page.getByPlaceholder("Нікнейм").pressSequentially(player.nickname);
  await page.getByRole("button", { name: "Зареєструватися", exact: true }).click();
  return player;
}

export const petName = (cyrillic: string, latin: string) =>
  test.info().project.name === "moz-firefox" ? latin : cyrillic;

export async function createPet(page: Page, name: string) {
  await expect(page.getByRole("heading", { name: "Знайомство з улюбленцем" })).toBeVisible();
  await page.getByPlaceholder("Ім'я улюбленця").pressSequentially(name);
  await page.getByRole("button", { name: "Створити улюбленця" }).click();
  await expect(page.getByRole("button", { name: /Погодувати/ })).toBeVisible();
}

export const stat = (page: Page, name: string) =>
  page.getByRole("progressbar", { name }).getAttribute("aria-valuenow").then(Number);
