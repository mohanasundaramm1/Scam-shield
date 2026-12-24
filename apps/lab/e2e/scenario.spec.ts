import { expect, test } from "@playwright/test";

test("scenario runner plays an eval case through the real screens against the local agent", async ({ page }) => {
  await page.goto("/start");
  await page.getByRole("button", { name: "Lab admin" }).click();
  await page.getByRole("link", { name: "Scenarios" }).click();
  await page.getByLabel("Case id contains").fill("scam_romance_1");
  await page.getByRole("button", { name: "Run" }).first().click();

  await expect(page).toHaveURL(/\/send\/snd_.*scenario=scam_romance_1/);
  await expect(page.getByText("On hold for a safety check")).toBeVisible();
  // the agent asks; the autopilot types the recorded answers
  await expect(page.getByText(/only met online/).first()).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/We met on a dating app/)).toBeVisible({ timeout: 15_000 });
  // the warning already moved the send to the fraud team, yet the check goes on: later questions and answers appear
  await expect(page.getByRole("log").getByText("Not at all.")).toBeVisible({ timeout: 30_000 });
  // the check ends in a call from the fraud team, and the result table matches the case
  await expect(page.getByText("Our fraud team will call you")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("table").getByText("match").first()).toBeVisible();
  await expect(page.getByRole("table").getByText("differs")).toHaveCount(0);
});

test("an English case that the rules decide alone needs no chat", async ({ page }) => {
  await page.goto("/start");
  await page.getByRole("button", { name: "Lab admin" }).click();
  await page.getByRole("link", { name: "Scenarios" }).click();
  await page.getByLabel("Case id contains").fill("ev_switch_lang");
  await page.getByRole("button", { name: "Run" }).first().click();
  await expect(page).toHaveURL(/scenario=ev_switch_lang/);
  await expect(page.getByText("To change the language").first()).toBeVisible({ timeout: 30_000 });
});
