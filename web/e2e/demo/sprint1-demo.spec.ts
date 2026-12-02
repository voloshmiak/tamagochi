import { expect, test } from "@playwright/test";
import { createPet, register, stat } from "../helpers";

test("Sprint 1 demo: register, create a pet and feed it", async ({ page }) => {
  await register(page);
  await page.waitForTimeout(1000);
  await createPet(page, "Мурчик");
  await page.waitForTimeout(1500);
  const satiety = await stat(page, "Ситість");
  await page.getByRole("button", { name: /Погодувати/ }).click();
  await expect.poll(() => stat(page, "Ситість")).toBeGreaterThan(satiety);
  await page.waitForTimeout(2500);
  await page.getByRole("button", { name: /Погратися/ }).click();
  await page.waitForTimeout(2500);
  await page.reload();
  await expect(page.getByRole("button", { name: /Погодувати/ })).toBeDisabled();
  await page.waitForTimeout(1500);
});
