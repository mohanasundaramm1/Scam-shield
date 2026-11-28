"""Generate state documentation and SQL enum from the canonical transition contract."""
from pathlib import Path
import json
import re
import sys
ROOT=Path(__file__).resolve().parents[2]
m=json.loads((ROOT/'config/risk/send_states.json').read_text())
rows=['| From | To | Actors | Guard |','| --- | --- | --- | --- |']
rows += [f"| `{t['source']}` | `{t['target']}` | {', '.join(t['actors'])} | `{t['guard']}` |" for t in m['transitions']]
p=ROOT/'docs/scam-shield/workflow.md';old=p.read_text();new=re.sub(r'<!-- STATES:START -->.*?<!-- STATES:END -->','<!-- STATES:START -->\n'+'\n'.join(rows)+'\n<!-- STATES:END -->',old,flags=re.S)
changes=[(p,old,new)]
p=ROOT/'api/sql/scam_shield.sql';old=p.read_text();new=re.sub(r"state\s+TEXT NOT NULL CHECK \(state IN \([^)]*\)\)","state                TEXT NOT NULL CHECK (state IN ("+','.join(repr(x) for x in m['states'])+"))",old,count=1)
changes.append((p,old,new))
for p,old,new in changes:
    if '--check' in sys.argv:
        if old!=new: raise SystemExit('would change: '+str(p.relative_to(ROOT)))
    else: p.write_text(new)
print('states current' if '--check' in sys.argv else 'states generated')
