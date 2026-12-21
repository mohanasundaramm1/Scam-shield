"""Fail if runtime source logs a field the SQL marks `-- restricted` (TM-16, REQ-SSN-004)."""
from pathlib import Path
import re

LOG_CALL = re.compile(r'(?:\blog(?:ger)?\.\w+|\blogging\.\w+|\bslog\.\w+|\bfmt\.Print\w*|\bprint)\s*\(([^\n]*)', re.I)
SOURCE = ('.go', '.py', '.ts', '.tsx')
SKIP = {'tests', 'node_modules', 'evals'}


def restricted_fields(sql: str) -> set[str]:
    """Column names on lines tagged `-- restricted` (not `-- no restricted fields`)."""
    out = set()
    for line in sql.splitlines():
        m = re.match(r'\s*(\w+)\s+[A-Z]', line)
        if m and re.search(r'--\s*restricted\b', line):
            out.add(m.group(1))
    return out


def scan(root: Path, fields: set[str]) -> list[str]:
    hits = []
    for base in ('services', 'backend', 'apps'):
        for f in (root / base).rglob('*') if (root / base).exists() else []:
            if f.suffix not in SOURCE or SKIP & set(f.parts):
                continue
            for n, line in enumerate(f.read_text(errors='ignore').splitlines(), 1):
                m = LOG_CALL.search(line)
                if m:
                    for field in fields:
                        if re.search(r'\b' + re.escape(field) + r'\b', m.group(1)):
                            hits.append(f'{f.relative_to(root)}:{n} logs restricted field {field}')
    return hits
