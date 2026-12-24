# Scam Shield Lab (frontend)

Next.js app that lets a tester play a customer, two fraud officers and the lab admin against the Go stand-in.
Spec: `docs/scam-shield/modules/frontend.md`. Built so far: role picker, send form, send status and chat, fallback form, activity, fraud queue and case page, lab panel, rules editor, scenario runner.

## Run it

```sh
# 1. the stand-in backend (port 8081)
cd backend && AGENTBRIDGE_SERVICE_TOKEN=lab-service-token-0123456789abcdef \
  CONTEXT_TOKEN_SEED=$(python3 -c "import os,base64;print(base64.b64encode(os.urandom(32)).decode())") \
  ADDR=127.0.0.1:8081 PACK_ROOT=$PWD/.. go run ./cmd/standin
# 2. the local agent worker (mock model; plays the scam-shield agent for the stand-in)
cd services/agents/src && AGENTBRIDGE_SERVICE_TOKEN=lab-service-token-0123456789abcdef CONTEXT_TOKEN_SEED=<same value as above> python -m marai_agents.local_worker
# 3. the app (port 3000)
cd apps/lab && npm install && npm run dev
```

The browser only talks to `localhost:3000`; `/api/*` is proxied to `LAB_BACKEND_URL` (default `http://127.0.0.1:8081`), so the session cookie and the stand-in's Origin check work. Types come from the contract: `npm run gen:api`.

## Test

`make test-lab` (typecheck + unit tests). `PYTHON=<python with services/agents/requirements.txt> npm run e2e` (needs `npx playwright install chromium` once) starts the stand-in, the local agent worker and the app, and runs `e2e/`: a scenario played through the real screens against the agent; fallback form, then two different officers release the send; the lab panel and rules editor.

The case list in the scenario runner is generated: `make gen` writes `src/lib/cases.generated.json` from `cases.jsonl` (`make check` fails if it is stale).
The worker answers by question, from the mock recordings of the case the lab last set up, so it plays recorded cases, not free chat.

## Live demo (real models, visible browser, video)

Needs `services/agents/.env` with `ANTHROPIC_API_KEY` (see `services/agents/.env.example`). Costs about a cent. Live runs are always explicit: the demo config sets `MODEL_MODE=anthropic` for the worker, and evals need `run_evals.py --live`; the env file cannot turn them on.

```sh
cd apps/lab && PYTHON=<python with the agent requirements> npx playwright test -c playwright.demo.config.ts
```

It starts the stand-in, the worker and the app, opens Chromium, types free-text answers into the chat, then opens the case as a fraud officer. The video is saved under `apps/lab/demo-recordings/` (git-ignored).
