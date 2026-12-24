import { defineConfig } from "@playwright/test";

// Live demo: a visible browser, video recording, and the REAL models (needs services/agents/.env).
// Run: PYTHON=<python with the agent requirements> npx playwright test -c playwright.demo.config.ts
const SERVICE_TOKEN = "lab-service-token-0123456789abcdef";
export default defineConfig({
  testDir: "./demo",
  timeout: 240_000,
  workers: 1,
  outputDir: "./demo-recordings",
  use: {
    baseURL: "http://localhost:3000",
    headless: false,
    viewport: { width: 1280, height: 860 },
    video: { mode: "on", size: { width: 1280, height: 860 } },
    launchOptions: { slowMo: 350 },
  },
  webServer: [
    {
      command: "go run ./cmd/standin",
      cwd: "../../backend",
      url: "http://127.0.0.1:8081/v1/lab/personas",
      reuseExistingServer: false,
      env: { AGENTBRIDGE_SERVICE_TOKEN: SERVICE_TOKEN, CONTEXT_TOKEN_SEED: Buffer.alloc(32, 7).toString("base64"), ADDR: "127.0.0.1:8081", PACK_ROOT: "../", STANDIN_TICK: "1" },
    },
    {
      command: `${process.env.PYTHON ?? "python3"} -m marai_agents.local_worker`,
      cwd: "../../services/agents/src",
      wait: { stderr: /polling/ },
      reuseExistingServer: false,
      env: { AGENTBRIDGE_SERVICE_TOKEN: SERVICE_TOKEN, CONTEXT_TOKEN_SEED: Buffer.alloc(32, 7).toString("base64"), STANDIN_URL: "http://127.0.0.1:8081", MODEL_MODE: "anthropic", PYTHONUNBUFFERED: "1" },
    },
    { command: "npm run dev", url: "http://localhost:3000", reuseExistingServer: false, timeout: 120_000 },
  ],
});
