"""Test the compiled local demo (no model, office files, or provider credentials)."""
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import urllib.error
import urllib.request
import urllib.parse

base = Path(__file__).resolve().parent
binary = Path(os.environ.get("PRIYAN_TEST_BINARY", base / "PriyanWork-linux"))
with tempfile.TemporaryDirectory() as tmp:
    sandbox = Path(tmp)
    proc = subprocess.Popen([str(binary), "-demo", "-no-browser"],
        stdout=subprocess.PIPE, text=True, env=dict(os.environ, XDG_CONFIG_HOME=tmp, TMPDIR=tmp))
    try:
        work_url = proc.stdout.readline().strip().split(" · ")[-1]
        assert work_url.startswith("http://127.0.0.1:") and work_url.endswith("/work")
        parsed = urllib.parse.urlsplit(work_url)
        url = urllib.parse.urlunsplit((parsed.scheme, parsed.netloc, "", "", ""))
        get = urllib.request.build_opener(urllib.request.ProxyHandler({})).open
        html = get(work_url, timeout=5).read().decode()
        csrf = re.search(r'name="priyan-session" content="([a-f0-9]{64})"', html).group(1)
        assert 'qwen3:1.7b' in html and 'id="actionChoice"' in html and 'value="save_demo_download"' in html
        js = get(url+"/workflow.js", timeout=5).read().decode()
        assert 'r.recipe.operation!==action' in js
        def request(path, payload, code=200):
            req=urllib.request.Request(url+path,
                data=json.dumps(payload, ensure_ascii=False).encode(),
                headers={"Origin":url,"X-Priyan-Session":csrf,"Content-Type":"application/json"})
            try:
                with get(req, timeout=5) as result:
                    assert result.status==code
                    return json.load(result)
            except urllib.error.HTTPError as error:
                assert error.code==code, error.read()
                return json.load(error)
        request("/api/work/plan",{"narration":"report-test.txt"},400)
        request("/api/work/plan",{"action":"delete","narration":"report-test.txt"},400)
        with (base/"testdata/planner_languages.json").open() as f:
            for x in json.load(f):
                r=request("/api/work/plan",{"action":"copy_demo_report","narration":x["narration"],
                    "provider":"ollama","send":True,"synthetic":True})
                assert r["mode"]=="local-template"
                assert r["recipe"]=={"operation":"copy_demo_report","source":"sample-report.txt","destination":x["destination"]}
        for op,names in {"copy_demo_report":["report-approved.txt","sample-report.txt"],
                         "save_demo_download":["download-approved.txt","bundled-demo-download"]}.items():
            dst,source=names
            r=request("/api/work/plan",{"action":op,"narration":"Synthetic example: "+dst})["recipe"]
            assert r=={"operation":op,"source":source,"destination":dst}
            before=set(sandbox.iterdir())
            p=request("/api/work/dry-run",{"recipe":r})
            assert p["writes"]==0 and set(sandbox.iterdir())==before
            token=p["token"]
            request("/api/work/run",{"recipe":r,"token":token},400)
            actual=request("/api/work/run",{"recipe":r,"token":token,"approved":True})
            folder=Path(actual["folder"])
            assert folder.parent.resolve()==sandbox.resolve()
            saved=folder/dst
            assert actual["verified"] and saved.stat().st_size==actual["bytes"]
            assert set(folder.iterdir())==({saved,folder/source} if op=="copy_demo_report" else {saved})
            request("/api/work/run",{"recipe":r,"token":token,"approved":True},409)
        print("PASS: compiled v0.1.1 localhost entry point; explicit action, six synthetic template fixtures, dry run/approval/replay guard, isolated copy and bundled save.")
    finally:
        proc.terminate();proc.wait(timeout=5)
