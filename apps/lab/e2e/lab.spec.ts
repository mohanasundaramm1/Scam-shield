import { expect, test } from "@playwright/test";

const ORIGIN = { Origin: "http://localhost:3000" };

test("lab admin sees a customer's send live, inspects it, flips the kill switch and activates a rule version", async ({ page, browser, request }) => {
  const me = await (await request.post("/api/v1/lab/login", { headers: ORIGIN, data: { role: "lab_admin", staff_id: "stf_admin" } })).json();
  expect((await request.post("/api/v1/lab/scenarios/setup", { headers: { ...ORIGIN, "X-CSRF-Token": me.csrf_token }, data: { case_id: "scam_romance_1" } })).ok()).toBeTruthy();

  await page.goto("/start");
  await page.getByRole("button", { name: "Lab admin" }).click();
  await expect(page.getByRole("heading", { name: "Lab panel" })).toBeVisible();
  await expect(page.getByText("Scam shield agent: running")).toBeVisible();

  // a customer makes a risky send in another browser; the admin's feed updates without a reload
  const cust = await (await browser.newContext()).newPage();
  await cust.goto("/start");
  await cust.getByRole("button", { name: /Margaret Hale/ }).click();
  await cust.goto("/send");
  await cust.getByLabel("Destination address").fill("tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu");
  await cust.getByLabel("Amount").fill("0.18947368");
  await cust.getByRole("button", { name: "Review", exact: true }).click();
  await cust.getByRole("button", { name: "Confirm and send" }).click();
  await expect(cust).toHaveURL(/\/send\/snd_/);
  await expect(page.getByText("risk.send_scored.v1").first()).toBeVisible();
  await expect(page.getByText("transfers.send_state.v1").first()).toBeVisible();

  // inspector
  await page.getByRole("combobox", { name: "Send" }).selectOption({ index: 1 });
  await expect(page.getByText("Score by factor")).toBeVisible();
  await expect(page.getByText("new_destination")).toBeVisible();
  await page.getByRole("button", { name: "Genuine" }).click();
  await expect(page.getByText("Saved: genuine")).toBeVisible();
  await expect(page.getByText("False holds*").locator("..")).toContainText("1");

  // kill switch is shown from the server's own announcement
  await page.getByRole("button", { name: "Pause agent" }).click();
  await expect(page.getByText("Scam shield agent: paused (kill switch on)")).toBeVisible();
  await page.getByRole("button", { name: "Resume agent" }).click();
  await expect(page.getByText("Scam shield agent: running")).toBeVisible();

  // rules: a changed file validates, shows its diff, needs a note and becomes the active version
  await page.getByRole("link", { name: "Rules" }).click();
  const box = page.getByLabel(/Rule file/);
  await expect(box).not.toHaveValue("");
  const text = await box.inputValue();
  const next = text.replace(/^version: (\d+)/m, (_m, v) => `version: ${Number(v) + 1}`);
  await box.fill(next);
  await page.getByRole("button", { name: "Validate" }).click();
  await expect(page.getByText("Valid", { exact: true })).toBeVisible();
  await expect(page.getByText(/Golden vectors that change band/)).toBeVisible();
  await page.getByRole("button", { name: "Review and activate" }).click();
  await expect(page.getByText("Changes to be activated")).toBeVisible();
  await expect(page.getByRole("button", { name: "Activate", exact: true })).toBeDisabled();
  await page.getByLabel(/Activation note/).fill("e2e check");
  await page.getByRole("button", { name: "Activate", exact: true }).click();
  await expect(page.getByText("Active", { exact: true })).toHaveCount(1);
  await expect(page.getByText("Replaced")).toHaveCount(1);
});

test("a curated situation sets up the customer and send, and the agent starts its questions", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Who do you want to be?" })).toBeVisible();
  await page.getByRole("button", { name: "Situation: Romance scam, she tells the truth" }).click();
  await expect(page).toHaveURL(/\/send\/snd_/);
  await expect(page.getByText("On hold for a safety check")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Scam Shield agent" })).toBeVisible();
  await expect(page.getByText(/Question 1 of 6/)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByLabel("Your answer")).toBeEnabled(); // played by hand: nothing types for the customer
});
