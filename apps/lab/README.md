# Scam Shield Lab (frontend)

Next.js app that lets a tester play a customer, two fraud officers and the lab admin against the Go stand-in.
Spec: `docs/scam-shield/modules/frontend.md`. Built so far: role picker, send form, send status and chat, fallback form, activity, fraud queue and case page, lab panel, rules editor.
The scenario runner comes next.

## Run it

```sh
# 1. the stand-in backend (port 8081)
cd backend && AGENTBRIDGE_SERVICE_TOKEN=lab-service-token-0123456789abcdef \
  CONTEXT_TOKEN_SEED=$(python3 -c "import os,base64;print(base64.b64encode(os.urandom(32)).decode())") \
  ADDR=127.0.0.1:8081 PACK_ROOT=$PWD/.. go run ./cmd/standin
# 2. the app (port 3000)
cd apps/lab && npm install && npm run dev
```

The browser only talks to `localhost:3000`; `/api/*` is proxied to `LAB_BACKEND_URL` (default `http://127.0.0.1:8081`), so the session cookie and the stand-in's Origin check work. Types come from the contract: `npm run gen:api`.

## Test

`make test-lab` (typecheck + unit tests). `npm run e2e` (needs `npx playwright install chromium` once) starts the stand-in and the app and runs `e2e/`: fallback form, then two different officers release the send; the lab panel and rules editor.
