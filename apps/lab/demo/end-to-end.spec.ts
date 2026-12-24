import { expect, test, type Page } from "@playwright/test";

// One continuous recording, light theme, real models:
// customer sends -> Scam Shield asks (live model) -> officer A calls back and approves -> officer B approves -> customer sees the result.
const ORIGIN = { Origin: "http://localhost:3000" };
const pause = (page: Page, ms = 1500) => page.waitForTimeout(ms);
const ANSWERS = [
  "Yes. I met David on a dating app a few months ago. We have never met in person, he works on an oil rig.",
  "Yes, he said it has to be today and I must not tell my daughter, she would worry.",
  "He says my money will double in a week.",
  "No, nobody like that",
  "No, I have not installed anything.",
  "No, nobody told me what to say.",
];

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => window.localStorage.setItem("marai-theme", "light"));
});

async function switchTo(page: Page, who: string | RegExp) {
  await page.getByRole("button", { name: "Account menu" }).click();
  await page.getByRole("link", { name: "Switch role" }).click();
  await page.getByRole("button", { name: who }).click();
}

test("end to end: customer, agent, two fraud officers, release", async ({ page, request }) => {
  test.setTimeout(900_000); // the demo config slows every action by 350 ms, so a full run is long
  const admin = await (await request.post("/api/v1/lab/login", { headers: ORIGIN, data: { role: "lab_admin", staff_id: "stf_admin" } })).json();
  await request.post("/api/v1/lab/scenarios/setup", { headers: { ...ORIGIN, "X-CSRF-Token": admin.csrf_token }, data: { case_id: "scam_romance_1" } });

  // 1. customer: home, then a large first-time send
  await page.goto("/");
  await pause(page, 2000);
  await page.getByRole("button", { name: /Margaret Hale/ }).click();
  await expect(page.getByText("Total balance")).toBeVisible();
  await pause(page, 3000);
  await page.goto("/send");
  await page.getByLabel("Amount").pressSequentially("0.18947368", { delay: 60 });
  await page.getByLabel("Destination address").fill("tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu");
  await pause(page, 1200);
  await page.getByRole("button", { name: "Review", exact: true }).click();
  await pause(page, 2500);
  await page.getByRole("button", { name: "Confirm and send" }).click();
  await expect(page.getByText("On hold for a safety check")).toBeVisible();
  const sendUrl = page.url();
  await pause(page, 3000);

  // 2. Scam Shield asks, the real model classifies and records
  await expect(page.getByText(/Question 1 of 6/)).toBeVisible({ timeout: 60_000 });
  for (const text of ANSWERS) {
    const box = page.getByLabel("Your answer");
    try { await expect(box).toBeEnabled({ timeout: 45_000 }); } catch { break; }
    await box.click();
    await box.fill(text.slice(0, -8)); // slowMo makes per-key typing very slow; type only the tail so it still looks typed
    await box.pressSequentially(text.slice(-8), { delay: 30 });
    await pause(page, 500);
    await page.keyboard.press("Enter");
    await pause(page, 2500);
  }
  await expect(page.getByRole("log").getByText(/Thank you/).first()).toBeVisible({ timeout: 60_000 });
  await expect(page.getByText("Our fraud team will call you", { exact: true })).toBeVisible();
  await pause(page, 4000);

  // 3. officer A: opens the case, calls the customer, approves
  await switchTo(page, "Fraud officer A");
  await expect(page.getByRole("heading", { name: "Fraud queue" })).toBeVisible();
  await pause(page, 3000);
  await page.getByRole("link", { name: /security|money|normal/ }).first().click();
  await expect(page.getByRole("heading", { name: "Scam check" })).toBeVisible();
  await pause(page, 3000);
  await page.getByRole("heading", { name: "Scam check" }).scrollIntoViewIfNeeded();
  await pause(page, 6000);
  await page.getByLabel(/I called the phone number on file/).check();
  await page.getByLabel("I reached the customer").check();
  await page.getByLabel("Notes").fill("Called the number on file. Customer says the payment is genuine.");
  await pause(page, 1500);
  await page.getByRole("button", { name: "Log call back" }).click();
  await expect(page.getByText("Call back logged.")).toBeVisible();
  await pause(page, 2000);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText(/Waiting for a second approver/).first()).toBeVisible();
  await pause(page, 4000);

  // 4. officer B: gives the second approval
  await switchTo(page, "Fraud officer B");
  await page.getByRole("link", { name: /security|money|normal/ }).first().click();
  await expect(page.getByText(/Waiting for a second approver/).first()).toBeVisible();
  await pause(page, 3000);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText("Released", { exact: false }).first()).toBeVisible();
  await pause(page, 4000);

  // 5. back to the customer: the send is no longer waiting for a call
  await switchTo(page, /Margaret Hale/);
  await page.goto(sendUrl);
  await expect(page.getByText("Our fraud team will call you", { exact: true })).toBeHidden({ timeout: 20_000 });
  await pause(page, 6000);
  await page.goto("/activity");
  await pause(page, 5000);
});
