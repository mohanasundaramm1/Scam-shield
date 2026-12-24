PYTHON ?= python3
COMPOSE = docker compose -f deploy/compose/scam-shield.compose.yml --env-file deploy/compose/.env
.PHONY: test-lab gen check check-integrated test-pack test-go test-agents evals lab-config up stop-signer down
# In Marai-X, merge these targets into the parent Makefile rather than replacing it.
gen:
	$(PYTHON) tools/scamshield/gen_states.py
	$(PYTHON) tools/scamshield/gen_openapi.py
	$(PYTHON) tools/scamshield/gen_fixtures.py
	$(PYTHON) tools/scamshield/gen_mock_script.py
	$(PYTHON) tools/scamshield/gen_lab_cases.py
check:
	$(PYTHON) tools/scamshield/check_pack.py .
check-integrated:
	$(PYTHON) tools/scamshield/check_pack.py . --integrated
test-pack:
	$(PYTHON) -m unittest discover -s tools/scamshield/tests -v
evals:
	$(PYTHON) -W ignore services/agents/evals/scam_shield/run_evals.py
test-agents:
	$(PYTHON) -W ignore -m unittest discover -s services/agents/tests
test-go:
	cd backend && go vet ./... && go test ./...
lab-config:
	$(PYTHON) tools/scamshield/lab_config.py
up:
	$(COMPOSE) up -d --build
stop-signer:
	$(COMPOSE) stop go-signer
down:
	$(COMPOSE) down

test-lab:
	cd apps/lab && npm ci --silent && npm run typecheck && npm test
