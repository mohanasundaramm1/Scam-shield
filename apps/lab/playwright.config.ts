import { defineConfig } from "@playwright/test";

const SERVICE_TOKEN = "lab-service-token-0123456789abcdef";
export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  workers: 1,
  use: { baseURL: "http://localhost:3000", trace: "retain-on-failure" },
  webServer: [
    {
      command: "go run ./cmd/standin",
      cwd: "../../backend",
      url: "http://127.0.0.1:8081/v1/lab/personas",
      reuseExistingServer: false,
      env: { AGENTBRIDGE_SERVICE_TOKEN: SERVICE_TOKEN, CONTEXT_TOKEN_SEED: Buffer.alloc(32, 7).toString("base64"), ADDR: "127.0.0.1:8081", PACK_ROOT: "../", STANDIN_TICK: "0" },
    },
    { command: "npm run dev", url: "http://localhost:3000", reuseExistingServer: false, timeout: 120_000 },
  ],
});
