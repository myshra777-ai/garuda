import json
import os
from pathlib import Path
import subprocess
lab=Path.cwd()
root=lab/"worktrees"/"talon-production"
root.mkdir(parents=True)
(lab/"evidence").mkdir(exist_ok=True)
cli=lab/"bin"/("garuda.exe" if os.name=="nt" else "garuda")
def put(path,text):
    p=root/path
    p.parent.mkdir(parents=True,exist_ok=True)
    p.write_text(text)
def git(*args):
    subprocess.run(["git","-c","user.name=Fixture","-c","user.email=fixture@example.invalid","-c","core.hooksPath=/dev/null",*args],cwd=root,check=True,timeout=20,capture_output=True)
def command(label,*args):
    p=subprocess.run([str(cli),*args],cwd=root,capture_output=True,text=True,encoding="utf-8",timeout=120)
    (lab/"evidence"/f"talon-retry-{label}.stdout").write_text(p.stdout, encoding="utf-8")
    (lab/"evidence"/f"talon-retry-{label}.stderr").write_text(p.stderr, encoding="utf-8")
    return p
put("go.mod","module example.invalid/talon\n\ngo 1.26.0\n")
put("internal/handler/service.go","package handler\nfunc Handle() {}\n")
put("internal/target/target.go","package target\nfunc Read() {}\n")
put("internal/handler/service_test.go","package handler\n")
put("policies/architecture.yaml",'''id: lab-layer-fence
title: Synthetic layer fence
language: go
scope:
  package: internal/handler
when:
  - type: layer_violation
    params:
      from_layer: "internal/handler|^handler$"
      to_layer: "internal/target|^target$"
then:
  decision: BLOCK
  reason: Handler cannot call target directly
''')
git("init","-q")
git("add",".")
git("commit","-qm","Fixture baseline")
ws="talon-production"
assert command("index","analyze",".","--workspace",ws,"--save").returncode==0
assert command("pre","talon","brief","--workspace",ws,"--target","Handle","--policies","policies","--json").returncode==0
common=("talon","guard",".","--workspace",ws,"--policies","policies","--auto-index=false","--json")
for mode,expected in [("standard","REVIEW"),("strict","BLOCK")]:
    p=command("test-"+mode,*common,"--files","internal/handler/service_test.go","--coverage-gate",mode)
    assert p.returncode==0,p.stderr
    data=json.loads(p.stdout)
    print(json.dumps({"case":"test source","mode":mode,"outcome":data["outcome"]}),flush=True)
    assert data["outcome"]==expected
put("internal/handler/service.go",'package handler\nimport "example.invalid/talon/internal/target"\nfunc Handle() { target.Read() }\n')
git("add","internal/handler/service.go")
assert command("dirty-index","analyze",".","--workspace",ws,"--save").returncode==0
p=command("production",*common,"--staged","--fail-on-block")
data=json.loads(p.stdout)
print(json.dumps({"case":"planted production violation","outcome":data["outcome"],"net_new":data["net_new_violations_count"],"exit":p.returncode}),flush=True)
assert data["outcome"]=="BLOCK" and p.returncode==2 and data["net_new_violations_count"]>0
