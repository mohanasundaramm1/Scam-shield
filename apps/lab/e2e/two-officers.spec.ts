import { expect, test, type APIRequestContext } from "@playwright/test";

const ORIGIN = { Origin: "http://localhost:3000" };
const BACKEND = "http://127.0.0.1:8081";
const SERVICE = { Authorization: "Bearer lab-service-token-0123456789abcdef" };

async function adminSetup(request: APIRequestContext, caseId: string) {
  const me = await (await request.post("/api/v1/lab/login", { headers: ORIGIN, data: { role: "lab_admin", staff_id: "stf_admin" } })).json();
  const res = await request.post("/api/v1/lab/scenarios/setup", { headers: { ...ORIGIN, "X-CSRF-Token": me.csrf_token }, data: { case_id: caseId } });
  expect(res.ok()).toBeTruthy();
}

test("agent down: the fallback form, then two different officers release the send", async ({ page, request, browser }) => {
  await adminSetup(request, "scam_romance_1");

  // customer: pick the persona, make a risky send
  await page.goto("/start");
  await expect(page.getByRole("note").first()).toContainText("no real money");
  await page.getByRole("button", { name: /Margaret Hale/ }).click();
  await expect(page).toHaveURL(/\/wallet$/);
  await expect(page.getByText("Total balance")).toBeVisible();
  await page.goto("/send");
  await page.getByLabel("Destination address").fill("tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu");
  await page.getByLabel("Amount").fill("0.18947368");
  await page.getByRole("button", { name: "Review", exact: true }).click();
  await page.getByRole("button", { name: "Confirm and send" }).click();
  await expect(page).toHaveURL(/\/send\/snd_/);
  const sendId = page.url().split("/").pop()!;
  await expect(page.getByText("On hold for a safety check")).toBeVisible();
  await expect(page.getByRole("button", { name: "Cancel this send" })).toBeVisible();

  // the agent fails: the page follows the server to the form without a reload
  const run = await (await request.post(`${BACKEND}/internal/v1/agentbridge/runs`, { headers: { ...SERVICE, "Idempotency-Key": "e2e-run-key-0123456789" }, data: { send_id: sendId, trigger_id: "e2e" } })).json();
  const fail = await request.post(`${BACKEND}/internal/v1/agentbridge/failures`, { headers: { ...SERVICE, "Idempotency-Key": "e2e-fail-key-0123456789" }, data: { run_id: run.run_id, reason: "model_unavailable" } });
  expect(fail.status()).toBe(204);
  await expect(page.getByRole("heading", { name: "A few quick questions" })).toBeVisible();
  await page.getByRole("group").nth(0).getByLabel("Yes").check();
  await page.getByRole("group").nth(1).getByLabel("No").check();
  await page.getByRole("group").nth(2).getByLabel("No").check();
  await page.getByRole("button", { name: "Submit answers" }).click();
  await expect(page.getByText("Our fraud team will call you")).toBeVisible();
  await expect(page.getByText(/ending in \d{4}/)).toBeVisible();

  // officer A: queue, case, call back, approve
  const a = await (await browser.newContext()).newPage();
  await a.goto("/start");
  await a.getByRole("button", { name: "Fraud officer A" }).click();
  await expect(a.getByRole("heading", { name: "Fraud queue" })).toBeVisible();
  await a.getByRole("link", { name: /security|money|normal/ }).first().click();
  await expect(a.getByRole("button", { name: "Approve" })).toBeDisabled();
  await a.getByLabel(/I called the phone number on file/).check();
  await a.getByLabel("I reached the customer").check();
  await a.getByRole("button", { name: "Log call back" }).click();
  await expect(a.getByText("Call back logged.")).toBeVisible();
  await expect(a.getByRole("button", { name: "Approve" })).toBeEnabled();
  await a.getByRole("button", { name: "Approve" }).click();
  await expect(a.getByText(/Waiting for a second approver/).first()).toBeVisible();
  const caseUrl = a.url();

  // the same officer cannot approve twice
  await a.reload();
  await expect(a.getByRole("button", { name: "Approve" })).toBeEnabled();
  await a.getByRole("button", { name: "Approve" }).click();
  await expect(a.getByRole("alert").filter({ hasText: /already approved|different officer/ })).toBeVisible();

  // officer B approves: the send leaves review
  const b = await (await browser.newContext()).newPage();
  await b.goto("/start");
  await b.getByRole("button", { name: "Fraud officer B" }).click();
  await b.goto(caseUrl);
  await expect(b.getByText(/Waiting for a second approver/).first()).toBeVisible();
  await b.getByRole("button", { name: "Approve" }).click();
  await expect(b.getByText("Released", { exact: false }).first()).toBeVisible();

  // the customer's page followed along
  await expect(page.getByText("Our fraud team will call you")).toBeHidden({ timeout: 15_000 });
});
