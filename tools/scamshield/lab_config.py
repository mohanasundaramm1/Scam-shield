"""Create local lab credentials without overwriting existing configuration."""
from pathlib import Path
import os
import secrets
import subprocess
ROOT=Path(__file__).resolve().parents[2]
d=ROOT/'deploy/compose'; keys=d/'keys';keys.mkdir(exist_ok=True,mode=0o700)
private=keys/'context_ed25519'; public=keys/'context_ed25519.pub'
old=os.umask(0o077)
try:
    if not private.exists():
        subprocess.run(['openssl','genpkey','-algorithm','ED25519','-out',str(private)],check=True)
    if not public.exists():
        subprocess.run(['openssl','pkey','-in',str(private),'-pubout','-out',str(public)],check=True)
    env=d/'.env'
    if not env.exists():
        env.write_text((d/'.env.example').read_text().replace('AGENTBRIDGE_SERVICE_TOKEN=','AGENTBRIDGE_SERVICE_TOKEN='+secrets.token_urlsafe(32)))
finally: os.umask(old)
print('Lab config prepared; existing files preserved. Runtime builds are required for make up.')
