"""Mandatory pack validation. --integrated additionally resolves parent dependencies.
Install tools/scamshield/requirements.txt. --fix updates traceability only.
"""
import argparse
import copy
import json
from pathlib import Path
import re
import subprocess
import sys

try:
    import yaml
    from jsonschema import Draft202012Validator
except ImportError as exc:
    raise SystemExit(f'Missing validation dependency: {exc}. Install tools/scamshield/requirements.txt')
from addresses import valid_address, destination_ref, synth_address
from scorer_ref import load_rules, score
from logscan import restricted_fields, scan

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('root',nargs='?',default='.')
parser.add_argument('--integrated',action='store_true')
parser.add_argument('--fix',action='store_true')
args=parser.parse_args();R=Path(args.root).resolve();fail=[]

def require(condition,message):
    if not condition: fail.append(message)

def read(rel): return json.loads((R/rel).read_text())

md=sorted((R/'docs/scam-shield').rglob('*.md'))
manifest=read('docs/scam-shield/integration-dependencies.json')
external=set(manifest['required_files'])
for f in md+[R/'SCAM_SHIELD_PACK.md']:
    for link in re.findall(r'\]\(([^)#\s]+)(?:#[^)]*)?\)',f.read_text()):
        if link.startswith(('http:','https:','mailto:')): continue
        target=(f.parent/link).resolve()
        try: rel=str(target.relative_to(R))
        except ValueError:
            fail.append(f'link escapes root: {f.name} -> {link}');continue
        require(target.exists() or (rel in external and not args.integrated),f'broken link: {f.relative_to(R)} -> {link}')
if args.integrated:
    for rel in external: require((R/rel).exists(),'missing integration dependency: '+rel)
reqs={}
for f in md:
    if f.name=='test-plan.md':continue
    for line in f.read_text().splitlines():
        if line.startswith('| REQ-SS'):
            cells=[c.strip() for c in line.strip().strip('|').split('|')];rid=cells[0]
            require(rid not in reqs,'duplicate requirement '+rid)
            tests=re.findall(r'T-SS[A-Z]-\d{3}',line)
            require(bool(tests) and tests[-1][2:]==rid[4:],'test mismatch '+rid)
            reqs[rid]=(str(f.relative_to(R/'docs/scam-shield')),cells[1])
rows=['| Requirement | Test | Defined in | Summary |','| --- | --- | --- | --- |']
for rid in sorted(reqs,key=lambda r:(r[4:7],r)):
    src,summary=reqs[rid];rows.append(f'| `{rid}` | `T-{rid[4:]}` | [{src}]({src}) | {summary} |')
p=R/'docs/scam-shield/test-plan.md';old=p.read_text()
new=re.sub(r'<!-- TRACEABILITY:START -->.*?<!-- TRACEABILITY:END -->','<!-- TRACEABILITY:START -->\n'+'\n'.join(rows)+'\n<!-- TRACEABILITY:END -->',old,flags=re.S)
if args.fix:p.write_text(new)
else:require(old==new,'traceability stale: run checker --fix')
contracts={}
for p in sorted((R/'api/mcp/tools').glob('*.json')):
    c=json.loads(p.read_text());contracts[c['title']]=c
    for k in ('input','output'):Draft202012Validator.check_schema(c[k])
    require('scam-shield' in c['x-marai']['used_by'],p.name+' missing scope')
docs={p.name:yaml.safe_load(p.read_text()) for p in (R/'api/openapi').glob('*.yaml')}
try:
    from openapi_spec_validator import validate
except ImportError:
    fail.append('OpenAPI validation REQUIRED: install openapi-spec-validator from tools/scamshield/requirements.txt')
else:
    for name,doc in docs.items():
        try:validate(doc)
        except Exception as exc:fail.append(f'{name}: {exc}')
internal=docs['scam-shield-internal.yaml']
for tool,request,response,strip in [('record_scam_answers','AnswersRequest','AnswersResult',['send_id','idempotency_key']),('check_address_risk','KytRequest','KytResult',[]),('get_send_score',None,'Score',[])]:
    c=contracts[tool]
    if request:
        expected=copy.deepcopy(c['input'])
        for k in strip:expected['properties'].pop(k);expected['required'].remove(k)
        require(expected==internal['components']['schemas'][request],'request drift '+tool)
    require(c['output']==internal['components']['schemas'][response],'output drift '+tool)
rules=load_rules(str(R/'config/risk/send_rules.yaml'))
for v in read('fixtures/scorer_vectors.json')['vectors']:
    actual=score(v['input'],rules)
    require(all(actual[k]==value for k,value in v['expected'].items()),'scorer mismatch '+v['name'])
addresses=read('fixtures/kyt_addresses.json')['addresses']
for a in addresses:
    require(valid_address(a['network'],a['address']),'invalid address '+a['label'])
    require(a['destination_ref']==destination_ref(a['network'],a['address']),'destination reference mismatch')
    require(a['address']==synth_address(f"{a['label']}-{a['index']}",a['network']),'non-synthetic address')
model=read('config/risk/send_states.json');states=set(model['states'])
require(len(states)==len(model['states']),'duplicate states')
require(set(model['terminal_states'])<=states,'invalid terminals')
seen=set()
for t in model['transitions']:
    pair=t['source'],t['target'];require(pair not in seen,'duplicate transition '+str(pair));seen.add(pair)
    require(t['source'] in states and t['target'] in states,'unknown transition state')
    require(t['source'] not in model['terminal_states'],'terminal transition')
    require(bool(t['actors']) and bool(t['guard']),'unguarded transition')
require(docs['scam-shield-app.yaml']['components']['schemas']['SendState']['enum']==model['states'],'state enum drift')
for script in ('gen_states.py','gen_openapi.py','gen_fixtures.py','gen_lab_cases.py'):
    run=subprocess.run([sys.executable,str(R/'tools/scamshield'/script),'--check'],cwd=R,capture_output=True,text=True)
    require(run.returncode==0,script+': '+run.stdout.strip()+' '+run.stderr.strip())
for hit in scan(R,restricted_fields((R/'api/sql/scam_shield.sql').read_text())):fail.append('log scan: '+hit)
run=subprocess.run([sys.executable,'-m','unittest','discover','-s',str(R/'tools/scamshield/tests'),'-q'],cwd=R,capture_output=True,text=True)
require(run.returncode==0,'regression suite: '+run.stdout+run.stderr)
print(f'{len(reqs)} requirements; {len(contracts)} tools; {len(docs)} OpenAPI documents; {len(states)} states')
print(('FAIL' if fail else 'OK')+f' ({len(fail)} findings; '+('integrated' if args.integrated else 'pack')+')')
for item in fail:print(' - '+item)
sys.exit(bool(fail))
