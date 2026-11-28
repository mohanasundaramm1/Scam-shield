# Marai-X Scam Shield build pack

Integrate this pack into the Marai-X repository. Merge Makefile targets; do not overwrite parent build targets or standards. Start at [docs/scam-shield/README.md](docs/scam-shield/README.md), then the authoritative [workflow](docs/scam-shield/workflow.md).

This directory contains contracts, executable reference/fixture tools and implementation specifications. Backend services, agent runtime and frontend are build tasks, not a runnable application yet.

```sh
python3 -m venv .venv
.venv/bin/pip install -r tools/scamshield/requirements.txt
make gen check test-pack PYTHON=.venv/bin/python
```

`make check` validates this pack and its declared integration dependency manifest. `make check-integrated` additionally requires those parent files. Runtime tests and live-model evals are separate acceptance gates. See [repair status](docs/scam-shield/repair-status.md).
