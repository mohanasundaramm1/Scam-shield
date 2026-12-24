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
    {
      // the local agent worker (mock model). PYTHON must be an interpreter with the agent requirements installed.
      command: `${process.env.PYTHON ?? "python3"} -m marai_agents.local_worker`,
      cwd: "../../services/agents/src",
      wait: { stderr: /polling/ },
      reuseExistingServer: false,
      env: { AGENTBRIDGE_SERVICE_TOKEN: SERVICE_TOKEN, CONTEXT_TOKEN_SEED: Buffer.alloc(32, 7).toString("base64"), STANDIN_URL: "http://127.0.0.1:8081", PYTHONUNBUFFERED: "1" },
    },
    { command: "npm run dev", url: "http://localhost:3000", reuseExistingServer: false, timeout: 120_000 },
  ],
});
