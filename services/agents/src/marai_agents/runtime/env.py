"""Load `services/agents/.env` (git-ignored) into the process environment. Only the agent runtime and the eval runner
call this. Values already in the environment win, and nothing here ever prints or logs a value.

MODEL_MODE is never taken from the file: spending money must be chosen on the command line or in the shell, not by a
leftover line in a file."""
import os
from pathlib import Path

NEVER_FROM_FILE = {"MODEL_MODE"}

ENV_FILE = Path(__file__).resolve().parents[3] / ".env"


def load_env(path: Path = ENV_FILE) -> list[str]:
    """Returns the NAMES it set (never the values)."""
    if not path.is_file():
        return []
    set_names = []
    for line in path.read_text().splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        name, _, value = line.partition("=")
        name, value = name.strip(), value.strip().strip('"').strip("'")
        if name and value and name not in NEVER_FROM_FILE and name not in os.environ:
            os.environ[name] = value
            set_names.append(name)
    return set_names
