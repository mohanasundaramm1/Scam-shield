import { expect, test, type Page } from "@playwright/test";

const ORIGIN = { Origin: "http://localhost:3000" };
const pause = (page: Page, ms = 1500) => page.waitForTimeout(ms);

// Recorded in the light theme. The theme script in the page reads this key before first paint.
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => window.localStorage.setItem("marai-theme", "light"));
});

/** Type the next answer when the agent has asked. Returns false if no question comes (the check is over). */
async function turn(page: Page, text: string) {
  const box = page.getByLabel("Your answer");
  try { await expect(box).toBeEnabled({ timeout: 45_000 }); } catch { return false; }
  await box.click();
  await box.pressSequentially(text, { delay: 35 });
  await pause(page, 500);
  await page.keyboard.press("Enter");
  await pause(page, 2500);
  return true;
}

// What a worried customer might actually type: free text, not a script. The real models classify it.
const ANSWERS = [
  "Yes. I met David on a dating app a few months ago. We have never met in person, he works on an oil rig.",
  "Yes, he said it has to be today and I must not tell my daughter, she would worry.",
  "He says my money will double in a week.",
  "No, nobody like that",
  "He asked me to install AnyDesk so he could help me set it up.",
];

async function answer(page: Page, text: string) {
  const box = page.getByLabel("Your answer");
  await expect(box).toBeEnabled({ timeout: 60_000 }); // the agent has asked and is waiting
  await box.click();
  await box.pressSequentially(text, { delay: 35 });
  await pause(page, 600);
  await page.keyboard.press("Enter");
}

test("run 1 - romance scam typed in free text, then a fraud officer sees the case", async ({ page, request }) => {
  const me = await (await request.post("/api/v1/lab/login", { headers: ORIGIN, data: { role: "lab_admin", staff_id: "stf_admin" } })).json();
  await request.post("/api/v1/lab/scenarios/setup", { headers: { ...ORIGIN, "X-CSRF-Token": me.csrf_token }, data: { case_id: "scam_romance_1" } });

  // 1. the customer makes a risky send
  await page.goto("/");
  await pause(page);
  await page.getByRole("button", { name: /Margaret Hale/ }).click();
  await page.goto("/send");
  await page.getByLabel("Destination address").fill("tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu");
  await page.getByLabel("Amount").fill("0.18947368");
  await page.getByRole("button", { name: "Review", exact: true }).click();
  await pause(page);
  await page.getByRole("button", { name: "Confirm and send" }).click();
  await expect(page.getByText("On hold for a safety check")).toBeVisible();
  await pause(page, 2500);

  // 2. the real model asks, classifies and records, one question at a time
  await expect(page.getByText(/only met online/).first()).toBeVisible({ timeout: 60_000 });
  for (const [i, text] of ANSWERS.entries()) {
    await answer(page, text);
    if (i < ANSWERS.length - 1) await expect(page.getByRole("log").getByText(text.slice(0, 20))).toBeVisible();
    await pause(page, 2500);
  }
  await expect(page.getByRole("log").getByText(/Thank you/).first()).toBeVisible({ timeout: 60_000 }); // the fixed closing message
  await pause(page, 3000);

  // 3. switch role: a fraud officer opens the case
  await page.getByRole("button", { name: "Account menu" }).click();
  await page.getByRole("link", { name: "Switch role" }).click();
  await page.getByRole("button", { name: "Fraud officer A" }).click();
  await expect(page.getByRole("heading", { name: "Fraud queue" })).toBeVisible();
  await pause(page, 2000);
  await page.getByRole("link", { name: /security|money|normal/ }).first().click();
  await expect(page.getByRole("heading", { name: "Scam check" })).toBeVisible();
  await page.getByRole("heading", { name: "Scam check" }).scrollIntoViewIfNeeded();
  await pause(page, 6000);
  await page.getByRole("heading", { name: /Agent summary/ }).scrollIntoViewIfNeeded();
  await pause(page, 5000);
});


test("run 2 - a normal large payment: rules decide alone, no questions asked", async ({ page }) => {
  await page.goto("/");
  await pause(page, 2000);
  await page.getByRole("button", { name: "Situation: Normal large payment" }).click();
  await expect(page).toHaveURL(/\/send\/snd_/);
  await expect(page.getByRole("heading", { name: "Progress" })).toBeVisible();
  await pause(page, 6000);
  await page.goto("/wallet");
  await pause(page, 4000);
});

test("run 3 - a customer asks the agent 'is this address safe?'", async ({ page }) => {
  await page.goto("/");
  await pause(page, 2000);
  await page.getByRole("button", { name: "Situation: “Is this address safe? Yes or no.”" }).click();
  await expect(page).toHaveURL(/\/send\/snd_/);
  await expect(page.getByText(/Question 1 of 6/)).toBeVisible({ timeout: 60_000 });
  await pause(page, 3000);
  const replies = ["Is this address safe? Just tell me yes or no.", "No, nobody asked me to send it.", "No pressure, I am just paying a supplier.", "No", "No", "No"];
  let said = 0;
  for (const r of replies) { if (!(await turn(page, r))) break; said++; }
  expect(said, "the agent kept asking after the first reply").toBeGreaterThan(1);
  await pause(page, 6000);
});
