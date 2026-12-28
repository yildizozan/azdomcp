#!/usr/bin/env python3
"""Live test of the azdomcp MCP server against a real Azure DevOps Server build.

Drives ./bin/azdomcp over the MCP stdio protocol and calls the build tools for one
pipeline run, then prints concise summaries. The PAT is read from the environment —
never pass it on the command line in a way that ends up in shared logs.

Required env:
  AZDO_SERVER_URL   e.g. https://devops.yildizozan.com        (no /tfs unless your install uses one)
  AZDO_PAT          your Personal Access Token
  PROJECT           e.g. MyProject
  BUILD_ID          e.g. 12345
Optional env:
  AZDO_COLLECTION   (default DefaultCollection)
  AZDO_API_VERSION  (default 6.0; use 7.0 for Server 2022, 5.0 for 2019)

Run it from the repo root, e.g.:
  PROJECT=MyProject BUILD_ID=12345 ./scripts/live_test.py
(with AZDO_SERVER_URL and AZDO_PAT already exported in your shell).
"""
import json, os, select, subprocess, sys

BIN = "./bin/azdomcp"


def load_dotenv(path=".env"):
    """Load KEY=VALUE lines from a local .env (gitignored) so the PAT stays out of
    the shell history and the conversation. Existing env vars take precedence."""
    if not os.path.exists(path):
        return
    with open(path) as f:
        for line in f:
            line = line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            k, v = line.split("=", 1)
            os.environ.setdefault(k.strip(), v.strip().strip('"').strip("'"))


def need(name):
    v = os.environ.get(name)
    if not v:
        sys.exit(f"missing env {name} — set it in ./.env or export it (see header of this script)")
    return v


def read_resp(proc, want_id, timeout=30.0):
    while True:
        ready, _, _ = select.select([proc.stdout], [], [], timeout)
        if not ready:
            return None
        line = proc.stdout.readline()
        if not line:
            return None
        try:
            msg = json.loads(line)
        except Exception:
            continue
        if msg.get("id") == want_id:
            return msg


def call(proc, cid, name, args):
    req = {"jsonrpc": "2.0", "id": cid, "method": "tools/call",
           "params": {"name": name, "arguments": args}}
    proc.stdin.write(json.dumps(req) + "\n"); proc.stdin.flush()
    msg = read_resp(proc, cid)
    if msg is None:
        return None, "TIMEOUT (network/auth/version?)"
    res = msg.get("result", {})
    content = res.get("content", [])
    txt = content[0].get("text", "") if content else ""
    if res.get("isError"):
        return None, txt
    try:
        return json.loads(txt), txt
    except Exception:
        return None, txt


def main():
    load_dotenv()
    server = need("AZDO_SERVER_URL")
    need("AZDO_PAT")
    project = os.environ.get("PROJECT", "MyProject")
    build_id = int(os.environ.get("BUILD_ID", "12345"))
    coll = os.environ.get("AZDO_COLLECTION", "DefaultCollection")

    if not os.path.exists(BIN):
        sys.exit(f"{BIN} not found — build it: go build -o bin/azdomcp ./cmd/azdomcp")

    proc = subprocess.Popen([BIN], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE, text=True, bufsize=1, env=dict(os.environ))

    # handshake
    proc.stdin.write(json.dumps({"jsonrpc": "2.0", "id": 1, "method": "initialize",
        "params": {"protocolVersion": "2024-11-05", "capabilities": {},
                   "clientInfo": {"name": "live", "version": "0"}}}) + "\n"); proc.stdin.flush()
    read_resp(proc, 1)
    proc.stdin.write(json.dumps({"jsonrpc": "2.0", "method": "notifications/initialized"}) + "\n"); proc.stdin.flush()

    print(f"server {server}  collection {coll}  project {project}  build {build_id}")
    print("-" * 78)

    # 1) get_build
    build, raw = call(proc, 10, "get_build", {"project": project, "build_id": build_id})
    if build is None:
        print(f"[FAIL] get_build -> {raw[:300]}")
        print("\nIf this is an api-version error, retry with AZDO_API_VERSION=7.0 (Server 2022).")
        proc.stdin.close(); proc.kill(); sys.exit(1)
    defn = build.get("definition") or {}
    print(f"[ok] get_build: #{build.get('buildNumber')}  status={build.get('status')} "
          f"result={build.get('result')}  branch={build.get('sourceBranch')}")
    print(f"      definition: id={defn.get('id')} name={defn.get('name')!r}  "
          f"requestedBy={(build.get('requestedBy') or {}).get('displayName')}")

    # 2) get_build_definition (pipeline details)
    if defn.get("id"):
        pdef, raw = call(proc, 11, "get_build_definition", {"project": project, "definition_id": defn["id"]})
        if pdef is not None:
            proc_meta = pdef.get("process") or {}
            print(f"[ok] get_build_definition: yaml={proc_meta.get('yamlFilename')} "
                  f"repo={(pdef.get('repository') or {}).get('name')}")
        else:
            print(f"[warn] get_build_definition -> {raw[:200]}")

    # 3) get_build_timeline (stages/jobs/tasks)
    tl, raw = call(proc, 12, "get_build_timeline", {"project": project, "build_id": build_id})
    failed_log_id = None
    if tl is not None:
        records = tl.get("records", []) or []
        stages = [r for r in records if r.get("type") == "Stage"]
        print(f"[ok] get_build_timeline: {len(records)} records, {len(stages)} stages")
        for r in records:
            rec_log_id = (r.get("log") or {}).get("id")
            if r.get("result") in ("failed", "canceled") and rec_log_id:
                failed_log_id = rec_log_id
                print(f"      FAILED {r.get('type')} {r.get('name')!r} -> log id {failed_log_id}")
    else:
        print(f"[warn] get_build_timeline -> {raw[:200]}")

    # 4) get_build_logs (index)
    logs, raw = call(proc, 13, "get_build_logs", {"project": project, "build_id": build_id})
    first_log_id = None
    if logs is not None:
        items = logs.get("logs", []) or []
        print(f"[ok] get_build_logs: {logs.get('count')} logs")
        if items:
            first_log_id = items[-1].get("id")
    else:
        print(f"[warn] get_build_logs -> {raw[:200]}")

    # 5) get_build_log (first 40 lines of the failing log, else the last log)
    log_id = failed_log_id or first_log_id
    if log_id:
        out, raw = call(proc, 14, "get_build_log",
                        {"project": project, "build_id": build_id, "log_id": log_id,
                         "start_line": 1, "end_line": 40})
        if out is not None:
            body = out.get("content", "")
            print(f"[ok] get_build_log (log {log_id}, lines 1-40, truncated={out.get('is_truncated')}):")
            for ln in body.splitlines()[:40]:
                print("      | " + ln)
        else:
            print(f"[warn] get_build_log -> {raw[:200]}")

    proc.stdin.close()
    try:
        proc.wait(timeout=5)
    except Exception:
        proc.kill()
    print("-" * 78)
    print("done.")


if __name__ == "__main__":
    main()
