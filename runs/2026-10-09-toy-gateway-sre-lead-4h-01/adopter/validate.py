import json,sys
from pathlib import Path
from jsonschema import Draft202012Validator
from referencing import Registry, Resource
S=Path('blast-radius/schema'); sch={p.name:json.loads(p.read_text()) for p in S.glob('*.json')}
reg=Registry().with_resources([(s['$id'],Resource.from_contents(s)) for s in sch.values()]+[(n,Resource.from_contents(s)) for n,s in sch.items()])
for f in sorted(Path('out/registers').glob('*.json')):
    n=f.stem+'.schema.json'
    if n not in sch: print(f.name,'no schema');continue
    errs=list(Draft202012Validator(sch[n],registry=reg).iter_errors(json.loads(f.read_text())))
    print(f.name,'OK' if not errs else [e.message[:150] for e in errs[:3]])
