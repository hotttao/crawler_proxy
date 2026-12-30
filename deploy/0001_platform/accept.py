"""Offline publication and browser checks against disposable, loopback-only Infra processes."""
import base64
from contextlib import ExitStack
from hashlib import sha256
import http.client
import json
import os
from pathlib import Path
import runpy
import secrets
import subprocess
import sys
import tempfile
from unittest.mock import patch
import uuid
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
INFRA = Path(os.environ.get("MEDIA_INFRA_DIR", ROOT.parent.parent / "github/media_infra")).resolve()
publication = runpy.run_path(str(INFRA / "deploy/scripts/0003_tests/0041_service_publication.py"))
lib = publication["lib"]
SERVICE = "media-crawler"
CAPABILITY = "list_crawl_capabilities"
SAMPLE = "https://crawler.example.com"


def send_http(port, path, headers, status, body=None):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        conn.request("POST" if body is not None else "GET", path,
                     None if body is None else json.dumps(body), headers)
        response = conn.getresponse()
        assert response.status == status, (path, response.status, status)
        if status == 200:
            return json.loads(response.read())
    finally:
        conn.close()


def gateway(stack, tmp, setup, sql, ip, rp, origin, *, legacy_network=True):
    for app in ("environment", "agent_gateway"):
        lib["run"]("go", "build", "-o", tmp + "/" + app, "./" + app)
    ep, _ = lib["start"](stack, tmp + "/environment", ENVIRONMENT_DATABASE_URL=setup("environment"))
    port, _ = lib["start"](stack, tmp + "/agent_gateway", ENVIRONMENT_URL=f"http://127.0.0.1:{ep}",
                           IDENTITY_URL=f"http://127.0.0.1:{ip}", RUNTIME_PLANE_URL=f"http://127.0.0.1:{rp}",
                           MCP_PROXY_PRIVATE_ORIGINS=origin if legacy_network else "")
    token, session = secrets.token_urlsafe(32), str(uuid.uuid4())
    digest = sha256(token.encode()).hexdigest()
    sql(f"INSERT INTO workspace_tokens(id,workspace_id,token_hash) VALUES ('w','w','{digest}')", "environment")
    # User b is viewing user a's shared workspace.
    sql(f"""INSERT INTO sessions(id,workspace_id,caller_user_id) VALUES ('s','w','b');
        INSERT INTO session_tokens(token,workspace_id,session_id) VALUES ('{session}','w','s')""", "runtime_plane")
    target = base64.urlsafe_b64encode(origin.encode()).decode().rstrip("=")
    headers = {"Authorization": "Bearer " + token, "X-Workspace-ID": "w", "X-Session-Token": session,
               "Accept": "application/json, text/event-stream", "Content-Type": "application/json",
               "MCP-Protocol-Version": "2025-11-25"}

    def rpc(method, params=None, status=200):
        payload = dict(jsonrpc="2.0", method=method, params=params or {})
        if not method.startswith("notifications/"):
            payload["id"] = 1
        return send_http(port, f"/workspace/v1/mcp/{target}/mcp", headers, status, payload)

    def config():
        result = lib["request"](port, "/workspace/v1/workspaces/w/config", auth=token)
        assert "mcp_services" not in result
        return result["platform_prompt"], json.loads(result["mcp_config"])["mcpServers"]

    return rpc, config


def reader_url(sql, db, bridge):
    # Only the fixture provisions and seeds the database. The real HTTP
    # process must be able to serve the panel without the owner's grants.
    endpoint = urlsplit(db)
    assert endpoint.hostname == "127.0.0.1" and endpoint.port and endpoint.path == "/control_plane"
    password = secrets.token_hex(24)
    sql(f"CREATE ROLE crawler_reader LOGIN PASSWORD '{password}'", "crawler")
    options = "\\set reader crawler_reader\n" + ("\\set bridge true\n" if bridge else "")
    sql(options + (HERE / "reader.sql").read_text(), "crawler")
    assert sql("""SELECT has_column_privilege('crawler_reader', 'credentials', 'confirmed_at', 'SELECT'),
                         has_column_privilege('crawler_reader', 'credentials', 'encrypted_cookie', 'SELECT'),
                         has_column_privilege('crawler_reader', 'credentials', 'account_ref', 'SELECT'),
                         has_table_privilege('crawler_reader', 'jobs', 'UPDATE')""", "crawler") == (
                             "t|f|f|f" if bridge else "f|f|f|f")
    return f"postgres://crawler_reader:{password}@127.0.0.1:{endpoint.port}/crawler?sslmode=disable"


def crawler(stack, tmp, sql, db, ip, port, *, bridge=False, issuer="https://infra.example.com"):
    binary = os.environ.get("CRAWLER_PROXY_BIN")
    if not binary:
        binary = tmp + "/proxy"
        subprocess.run(["go", "build", "-o", binary, "./crawler_proxy"], cwd=ROOT, check=True)
    sql("CREATE DATABASE crawler", "postgres")
    migrations = sorted((ROOT / "crawler_proxy/migrations").glob("*.up.sql"))
    assert [p.name[:6] for p in migrations] == [f"{n:06}" for n in range(1, 8)]
    sql("\n".join(p.read_text() for p in migrations), "crawler")
    for owner in ("a", "b"):
        job = str(uuid.uuid4())
        sql(f"""INSERT INTO jobs(id,owner_id,credential_id,platform,operation,params,status,created_at)
                VALUES ('{job}','{owner}',gen_random_uuid(),'dy','detail','{{}}','succeeded',now());
                INSERT INTO job_results VALUES ('{job}',0,'video','{{"title":"sample-{owner}"}}');""", "crawler")
    lib["start"](stack, [binary, "-config", str(ROOT / "crawler_proxy/conf/infra.yaml")], port,
                 DEPLOYMENT_MODE="infra", CRAWLER_INFRA_MANAGE="false", CRAWLER_INFRA_EXECUTE="false",
                 CRAWLER_INFRA_BRIDGE="true" if bridge else "false",
                 DATABASE_URL=reader_url(sql, db, bridge),
                 COOKIE_KEY_FILE=tmp + "/crawler.key", CRAWLER_DATA=tmp + "/jobs",
                 CRAWLER_INFRA_ISSUER=issuer,
                 CRAWLER_INFRA_JWKS_URL=f"http://127.0.0.1:{ip}/.well-known/jwks.json")


def check(stack, tmp):
    port, cp, rp = lib["helpers"]["free_ports"](3)
    origin, web = f"http://127.0.0.1:{port}", f"http://127.0.0.1:{cp}"
    policy = Path(tmp, "policy.json")
    bundle = (HERE / "dist/media-crawler.js").read_bytes()
    digest = sha256(bundle).hexdigest()

    def authorize(panel=False, enabled=False, *, agent=True, mcp_path="/mcp"):
        filename = "policy-panel.json" if panel else "policy.json"
        config = json.loads((HERE / filename).read_text().replace(SAMPLE, origin))
        service, = config["services"]
        assert service["enabled"] is False and service["agent"] == [CAPABILITY]
        assert service["mcp_url"] == origin + "/mcp"
        service["mcp_url"] = origin + mcp_path
        if not agent:
            service["agent"] = []
        service.update(enabled=enabled, provider_id="example")  # Temporary publication grant fixture.
        policy.write_text(json.dumps(config))

    authorize()
    keys = {name: secrets.token_hex(32) for name in ("GATEWAY_ENVIRONMENT_KEY", "GATEWAY_IDENTITY_KEY",
                                                     "GATEWAY_RUNTIME_KEY", "GATEWAY_CONTROL_KEY", "IDENTITY_CONTROL_KEY")}
    keys.update(SERVICE_POLICY_FILE=str(policy), INTERNAL_SERVICE_IDS=SERVICE, WEB_PUBLIC_URL=web, CONTROL_PLANE_URL=web)
    stack.enter_context(patch.dict(os.environ, **keys))
    cp, ip, sql, key, reg, admin, db, setup = publication["platform"](
        stack, tmp, SERVICE, origin, control_port=cp, runtime_port=rp)
    crawler(stack, tmp, sql, db, ip, port)
    rpc, config = gateway(stack, tmp, setup, sql, ip, rp, origin)
    users = {name: lib["jwt"](name, key) for name in ("a", "b", "c")}

    def apply(panel=False, *, rejected=False, reference=False, dry=False):
        args = [sys.executable, "-IB", str(HERE / "register.py"), "--service-origin", origin]
        env = dict(INFRA_CLI=tmp + "/infra", TMPDIR=tmp)
        if panel:
            args.extend(["--plugin", "--version", "1.0.0"])
        if not dry:
            args.append("--apply")
            env.update(PLATFORM_URL=web, REGISTRATION_TOKEN=secrets.token_hex(32) if rejected else reg)
        if panel and not reference and not dry:
            env.update(PLUGIN_ADMIN_TOKEN=admin)
        if reference:
            args.append("--spec-only")
        proc = subprocess.run(args, capture_output=True, text=True, timeout=15, env=env)
        assert (proc.returncode != 0) == rejected, "unexpected CLI status"
        receipt = json.loads(proc.stdout)
        assert receipt["service_id"] == SERVICE and receipt["correlation_id"]
        if panel:
            assert receipt["plugin"]["sha256"] == digest
        return receipt

    def bind(name=SERVICE, tail="/mcp", disabled=False):
        servers = {name: {"url": origin + tail, "disabled": disabled}} if name else {}
        config = json.dumps({"mcpServers": servers})
        sql(f"UPDATE workspace_config SET mcp_config='{config}' WHERE workspace_id='w'")

    def catalog():
        rows = lib["request"](cp, "/api/mcp-catalog", auth=users["a"])
        return next(row for row in rows if row["id"] == SERVICE)

    def panel(user, status=200, operation=None, args=None, source=web):
        headers = {"X-Workspace-ID": "w", "Cookie": "token=" + users[user],
                   "Origin": source, "Content-Type": "application/json"}
        body = dict(operation=operation, arguments=args or {}) if operation else None
        return send_http(cp, "/_saas/media-crawler/" + ("catalog" if body else "me"), headers, status, body)

    apply(dry=True)
    apply(panel=True, dry=True)
    assert apply()["catalog"]["changed"]
    description = catalog()["description"]
    assert CAPABILITY in description
    legacy = "查询采集能力"

    def guidance(expected=None):
        prompt, servers = config()
        assert prompt.count(f'"id":"{SERVICE}"') == int(expected is not None)
        for text in (description, legacy):
            assert prompt.count(json.dumps(text, ensure_ascii=False)) == int(text == expected), text
        return servers

    assert lib["request"](ip, "/api/mcp-oauth/discover", 200, "POST", users["a"],
                          dict(url=origin + "/mcp")) == {"oauth_required": False}
    print("PASS internal service discovery without OAuth")

    # Simulate an existing catalog entry, then upgrade it through the real CLI.
    sql(f"UPDATE mcp_catalog SET description='{legacy}' WHERE id='{SERVICE}'")
    bind()
    rpc("tools/list", status=403)
    guidance()
    authorize(enabled=True)
    assert SERVICE in guidance(legacy)
    assert apply()["catalog"]["changed"]
    before = catalog()
    assert before["url"] == origin + "/mcp" and not before.get("ui_panel")
    assert before["description"] == description
    assert SERVICE in guidance(description)
    authorize(enabled=True, mcp_path="/different")
    guidance()
    rpc("tools/list", status=403)
    authorize(enabled=True)
    for args, status in [({"name": ""}, 404), ({"disabled": True}, 404), ({"tail": "/different"}, 404),
                         ({"name": "wrong-service"}, 404)]:
        bind(**args)
        rpc("tools/list", status=status)
        servers = guidance()
        if args.get("disabled"):
            assert SERVICE not in servers
    bind()
    assert SERVICE in guidance(description)
    print("PASS Gateway prompt on catalog upgrade, policy target change and workspace binding changes")
    hello = rpc("initialize", dict(protocolVersion="2025-11-25", capabilities={},
                                   clientInfo=dict(name="e2e", version="1.0")))
    assert hello["result"]["serverInfo"]["name"] == SERVICE
    rpc("notifications/initialized", status=202)
    assert [tool["name"] for tool in rpc("tools/list")["result"]["tools"]] == [CAPABILITY]
    result = rpc("tools/call", dict(name=CAPABILITY, arguments={}))["result"]
    assert result["structuredContent"] == {"items": [], "ready": False}
    assert rpc("tools/call", dict(name="list_crawl_jobs", arguments={}))["error"]["code"] == -32602
    print("PASS MCP publication, disabled/unbound/wrong key and URL, gateway capabilities, private command denial")

    authorize(panel=True)
    failed = apply(panel=True, rejected=True)
    assert failed["plugin"]["state"] == "uploaded" and failed["catalog"]["state"] == "rejected"
    assert catalog() == before
    assert apply(panel=True, reference=True)["catalog"]["changed"]
    assert apply(panel=True)["plugin"]["state"] == "reused"
    row = catalog()
    assert row["description"] == description
    assert row["ui_panel"] == SERVICE and row["saas_url"] == origin + "/v1"
    plugin, = lib["request"](cp, "/api/plugins", auth=users["a"])
    assert plugin["id"] == SERVICE + "-web" and plugin["owns"]["panels"][0]["id"] == SERVICE
    assert lib["helpers"]["get_bytes"](cp, plugin["bundleUrl"], token=users["a"])[1] == bundle
    panel("a", 403)
    guidance()
    authorize(panel=True, enabled=True)
    guidance(description)
    authorize(panel=True, enabled=True, agent=False)
    guidance()
    rpc("tools/list", status=403)
    assert panel("a")["id"] == "a"
    authorize(panel=True, enabled=True)
    guidance(description)
    print("PASS Agent permission withdrawal with panel access retained")
    for change in (dict(name=""), dict(disabled=True), dict(name="wrong-service"), dict(tail="/different")):
        bind(**change)
        panel("a", 403)
    bind()
    panel("c", 403)
    panel("b", 403, "list_crawl_jobs", source="https://unrelated.invalid")
    panel("b", 403, "submit_crawl_jobs")
    for user in ("a", "b"):
        identity = panel(user)
        assert identity["id"] == user and identity["workspace_id"] == "w"
        data = panel(user, operation="list_crawl_jobs")["data"]
        job = data["items"][0]["job_id"]
        assert data["total"] == 1 and job == sql(f"SELECT id FROM jobs WHERE owner_id='{user}'", "crawler")
        other = sql(f"SELECT id FROM jobs WHERE owner_id<>'{user}'", "crawler")
        panel(user, 404, "list_crawl_results", dict(job_id=other))
    print("PASS failed catalog after upload, reference-only recovery, plugin reuse and digest", digest)
    print("PASS shared workspace viewer isolation, unrelated users, foreign jobs, Origin and write denial")

    env = {k: os.environ[k] for k in ("PATH", "HOME", "TMPDIR", "PLAYWRIGHT_BROWSERS_PATH") if k in os.environ}
    subprocess.run(["node", str(HERE / "panel.mjs")], env=env, check=True, timeout=60, text=True,
                   input=json.dumps(dict(web=web, identity=f"http://127.0.0.1:{ip}", users=users)))
    sql("UPDATE plugins SET enabled=false WHERE id='media-crawler-web'")
    panel("b", 403)
    assert rpc("tools/list")["result"]["tools"]
    guidance(description)
    authorize(panel=True)
    rpc("tools/list", status=403)
    guidance()
    assert apply()["catalog"]["changed"]
    after = catalog()
    for field in ("id", "url", "label", "description", "group", "ui_panel", "saas_url"):
        assert after.get(field) == before.get(field), field
    authorize()
    guidance()
    assert sql("SELECT count(*) FROM mcp_oauth_tokens", "identity") == "0"
    assert sql("SELECT count(*) FROM jobs", "crawler") == "2"
    assert not Path(tmp, "crawler.key").exists() and not Path(tmp, "jobs").exists()
    print("PASS disabled plugin, independent MCP, disabled policy, rollback to tools-only catalog, no writes")


if __name__ == "__main__":
    if not __debug__:
        raise RuntimeError("Python assertions are required")
    os.chdir(INFRA)
    # Never pass developer DB, application or publication credentials to test processes.
    env = {k: os.environ[k] for k in ("PATH", "HOME", "USER", "GOCACHE", "GOPATH", "TMPDIR",
                                    "PLAYWRIGHT_BROWSERS_PATH", "CRAWLER_PROXY_BIN") if k in os.environ}
    with patch.dict(os.environ, env, clear=True), ExitStack() as stack:
        check(stack, stack.enter_context(tempfile.TemporaryDirectory()))
