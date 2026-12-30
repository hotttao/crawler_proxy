"""Test migration, or --fresh for a new v2 service. Ephemeral local databases and TLS only."""
import argparse
from contextlib import ExitStack
from hashlib import sha256
import json
import os
from pathlib import Path
import runpy
import secrets
import subprocess
import sys
import tempfile
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
legacy = runpy.run_path(str(HERE / "accept.py"))
INFRA = legacy["INFRA"]
bridge = runpy.run_path(str(INFRA / "deploy/scripts/0003_tests/0050_cookiebridge_site_status.py"))
lib = legacy["lib"]
request, run, start = lib["request"], lib["run"], lib["start"]
SERVICE, CAPABILITY = legacy["SERVICE"], legacy["CAPABILITY"]
STATUS, RECEIPT = "list_crawl_site_statuses", "get_crawl_site_receipt"
REGISTRATIONS = "/api/admin/service-registrations"
REVIEW = "/api/admin/service-revisions/" + SERVICE
CATALOG = bridge["catalog_path"]


def legacy_config(tmp, origin):
    # Use the same provider on both sides of the migration. Keep the original
    # v1 permissions enabled throughout, including the v2 revocation checks.
    policy, grants = Path(tmp, "policy.json"), Path(tmp, "grants.json")
    cfg = json.loads((HERE / "policy-panel.json").read_text().replace(legacy["SAMPLE"], origin))
    service, = cfg["services"]
    service["enabled"] = True
    policy.write_text(json.dumps(cfg))
    provider = service["provider_id"]
    grants.write_text(json.dumps([dict(provider_id=provider, service_id=SERVICE,
                                       allowed_origins=[origin], grant_revision=service["grant_revision"])]))
    return provider, dict(SERVICE_POLICY_FILE=str(policy), INTERNAL_SERVICE_IDS="@policy",
                          PUBLICATION_GRANTS_FILE=str(grants), PUBLICATION_TOKEN_KEY=secrets.token_hex(32))


def platform(stack, tmp, port, origin, cp, rp, web, fresh):
    # A new installation has no per-service files, upload credentials or
    # private-origin allowances. Both network grants must come from Identity.
    provider, files = ("crawler-provider", {}) if fresh else legacy_config(tmp, origin)
    allowed = "" if fresh else origin
    keys = {k: secrets.token_hex(32) for k in ("GATEWAY_ENVIRONMENT_KEY", "GATEWAY_IDENTITY_KEY",
            "GATEWAY_RUNTIME_KEY", "GATEWAY_CONTROL_KEY", "IDENTITY_CONTROL_KEY", "ENVIRONMENT_CONTROL_KEY")}
    control = f"http://127.0.0.1:{cp}"
    with patch.dict(os.environ, **keys, WEB_PUBLIC_URL=web, CONTROL_PLANE_URL=control):
        with patch.dict(os.environ, **files, DESKTOP_INFRA_ORIGIN=web,
                        PLATFORM_SIGNING_KEY=run("openssl", "genpkey", "-algorithm", "EC", "-pkeyopt",
                                                 "ec_paramgen_curve:P-256")):
            setup, _, sql, key, internal, ip, db = lib["fixture"](stack, tmp)
            if not fresh:
                run("go", "build", "-o", tmp + "/issue", "./identity/cmd/issue_registration_token")
                registration = run(tmp + "/issue", "-provider", provider, "-service", SERVICE)
        for name, pkg in (("infra", "control_plane/cmd/infra"), ("runtime_plane", "runtime_plane")):
            run("go", "build", "-o", tmp + "/" + name, "./" + pkg)
        upload = "" if fresh else secrets.token_hex(32)
        start(stack, tmp + "/runtime_plane", rp, RUNTIME_PLANE_DATABASE_URL=setup("runtime_plane"),
              WORKSPACE_RUNTIME_KEY=internal)
        start(stack, tmp + "/control_plane", cp, CONTROL_PLANE_DATABASE_URL=db, PLUGIN_ADMIN_TOKEN=upload,
              IDENTITY_URL=f"http://127.0.0.1:{ip}", RUNTIME_PLANE_URL=f"http://127.0.0.1:{rp}",
              WORKSPACE_IDENTITY_KEY=internal, WORKSPACE_RUNTIME_KEY=internal, MCP_PROXY_PRIVATE_ORIGINS=allowed)
        rpc, config = legacy["gateway"](stack, tmp, setup, sql, ip, rp, origin, legacy_network=not fresh)
    legacy["crawler"](stack, tmp, sql, db, ip, port, bridge=True,
                      issuer=web if fresh else "https://infra.example.com")
    if not fresh:
        applied = bridge["run"](sys.executable, "-IB", HERE / "register.py", "--service-origin", origin,
                                "--plugin", "--version", "1.0.0", "--apply", env=dict(
                                    PLATFORM_URL=control, INFRA_CLI=tmp + "/infra", REGISTRATION_TOKEN=registration,
                                    PLUGIN_ADMIN_TOKEN=upload, TMPDIR=tmp))
        assert json.loads(applied)["catalog"]["changed"]
    sql("UPDATE users SET role='admin' WHERE id='c'", "identity")
    return sql, ip, lib["jwt"]("c", key, "admin"), provider, rpc, config


def prepare(tmp, origin, name, *flags):
    folder = Path(tmp, name)
    subprocess.run([sys.executable, "-IB", HERE / "prepare.py", "--service-origin", origin, "--version",
                    "1.0.0", "--release-dir", folder, *flags], check=True, timeout=15, env={})
    subprocess.run(["sha256sum", "--check", "--status", "SHA256SUMS"], cwd=folder, check=True)
    return folder / "service.yaml"


def check(stack, tmp, fresh):
    port, cp, rp, public = lib["helpers"]["free_ports"](4)
    origin, web = f"http://127.0.0.1:{port}", f"https://127.0.0.1:{public}"
    with bridge["quiet_services"]():
        sql, ip, admin, provider, rpc, config = platform(stack, tmp, port, origin, cp, rp, web, fresh)
    post, _ = bridge["gateway"](stack, Path(tmp), public, ip, cp)
    password = secrets.token_urlsafe(24)
    hashed = bridge["run"]("go", "run", "./identity/cmd/local_hash", data=password.encode()+b"\n").decode()
    sql(f"UPDATE users SET password_hash='{hashed}' WHERE id IN ('a','b')", "identity")
    owner, alice = bridge["login"](post, web, "a", "alice", password)
    binding = json.dumps({"mcpServers": {SERVICE: {"url": origin + "/mcp"}}})

    def bind():
        sql(f"UPDATE workspace_config SET mcp_config='{binding}' WHERE workspace_id='w'")

    bundle = (HERE / "dist/media-crawler.js").read_bytes()

    def installed():
        assert sql("SELECT mcp_config FROM workspace_config WHERE workspace_id='w'") == binding
        rows = request(cp, "/api/mcp-catalog", auth=admin)
        row, = [r for r in rows if r["id"] == SERVICE]
        assert row["url"] == origin + "/mcp" and row["saas_url"] == origin + "/v1" and row["ui_panel"] == SERVICE
        plugin, = request(cp, "/api/plugins", auth=admin)
        assert plugin["id"] == SERVICE + "-web" and plugin["version"] == "1.0.0" and plugin["lazy"]
        assert [p["id"] for p in plugin["owns"]["panels"]] == [SERVICE]
        assert lib["helpers"]["get_bytes"](cp, plugin["bundleUrl"], token=admin)[1] == bundle
        prompt, servers = config()
        assert SERVICE in servers and prompt.count(json.dumps(row["description"], ensure_ascii=False)) == 1
        return {k: row.get(k) for k in ("id", "url", "params", "saas_url", "ui_panel", "label", "group", "description")}

    def agent():
        assert [t["name"] for t in rpc("tools/list")["result"]["tools"]] == [CAPABILITY]
        result = rpc("tools/call", dict(name=CAPABILITY, arguments={}))["result"]
        assert result["structuredContent"] == {"items": [], "ready": False}
        for forbidden in ("list_crawl_jobs", STATUS):
            assert rpc("tools/call", dict(name=forbidden, arguments={}))["error"]["code"] == -32602

    def panel(cookie, operation=None, status=200, **arguments):
        headers = {"Cookie": cookie, "Origin": web, "X-Workspace-ID": "w"}
        if not operation:
            return post(f"/_saas/{SERVICE}/me", "", status, method="GET", headers=headers)
        return post(CATALOG, dict(operation=operation, arguments=arguments), status, headers=headers)

    def jobs(user, cookie):
        me = panel(cookie)
        assert me["id"] == user and me["workspace_id"] == "w"
        own = sql(f"SELECT id FROM jobs WHERE owner_id='{user}'", "crawler")
        other = sql(f"SELECT id FROM jobs WHERE owner_id<>'{user}'", "crawler")
        listed = panel(cookie, "list_crawl_jobs")["data"]
        assert listed["total"] == 1 and listed["items"][0]["job_id"] == own
        mine, hidden = panel(cookie, "get_crawl_jobs", job_ids=[own, other])["data"]["items"]
        assert mine["data"]["job_id"] == own and hidden["error"]["code"] == "not_found"
        assert panel(cookie, CAPABILITY)["data"]["items"] == []
        assert f"sample-{user}" in json.dumps(panel(cookie, "list_crawl_results", job_id=own)["data"])
        panel(cookie, "list_crawl_results", 404, job_id=other)
        panel(cookie, STATUS, 403, platforms=["dy"])
        panel(cookie, "submit_crawl_jobs", 403)

    if not fresh:
        bind()
        old = installed()
        agent()
        jobs("a", alice)
        print("PASS v1 catalog, workspace binding, real MCP and signed panel")
    cmd = dict(service_id=SERVICE, provider_id=provider, request_id="register")
    credential = request(ip, REGISTRATIONS, 200, "POST", admin, cmd)["credential"]

    def cli(verb, spec=None, *flags):
        target = ["-f", spec] if spec else ["--id", SERVICE]
        result = subprocess.run([tmp + "/infra", "service", verb, *target, *flags], capture_output=True,
                                text=True, timeout=20, env=dict(PLATFORM_URL=f"http://127.0.0.1:{cp}",
                                                               SERVICE_CREDENTIAL=credential))
        assert credential not in result.stderr + result.stdout
        assert result.returncode == 0, (verb, result.stderr)
        return json.loads(result.stdout)

    def submit(spec, base, rid):
        return cli("submit", spec, "--base-version", str(base), "--request-id", rid)

    def approve(preview, version):
        state = request(cp, REVIEW, auth=admin)
        pending = state["pending"]
        assert pending["version"] == version and pending["digest"] == preview["result"]["digest"]
        assert state["missing"] == preview["missing"]
        decision = dict(version=version, digest=pending["digest"], expected_revision=state["policy_revision"],
                        request_id=f"approve-{version}", approve=state["missing"])
        request(cp, REVIEW + "/approve", 200, "POST", admin, decision)
        live = cli("status")
        assert not live.get("pending") and not live.get("missing")
        assert live["current"]["version"] == version and live["current"]["digest"] == pending["digest"]
        return decision

    expanded = prepare(tmp, origin, "bridge", "--bridge")
    spec = expanded if fresh else prepare(tmp, origin, "panel")
    assert not cli("status").get("current")
    preview = cli("preview", spec)
    assert bool(preview["result"].get("migration")) != fresh
    assert len(preview["missing"]) == (16 if fresh else 14)
    assert {r["purpose"] for r in preview["missing"] if r["kind"] == "network" and r["private"]} == {"mcp", "saas"}
    plugin, = [r for r in preview["missing"] if r["kind"] == "plugin"]
    assert plugin["sha256"] == sha256(bundle).hexdigest()
    assert not cli("status").get("pending")
    first = submit(spec, 0, "initial")
    assert bool(first["pending"].get("migration")) != fresh
    assert first["pending"].get("base_version", 0) == 0 and not first.get("current")
    if fresh:
        assert not request(cp, "/api/plugins", auth=admin)
        assert all(r["id"] != SERVICE for r in request(cp, "/api/mcp-catalog", auth=admin))
    else:
        assert installed() == old
        agent()
        jobs("a", alice)
    decision = approve(preview, 1)
    if fresh:
        panel(alice, status=403)
        bind()
        old = installed()
        print("PASS first release without legacy files, manual private origins or plugin credentials")
    else:
        assert installed() == old
        print("PASS migration approval, unchanged catalog, plugin bytes and binding")
    viewer, bob = bridge["login"](post, web, "b", "bob", password)
    agent()
    jobs("a", alice)
    jobs("b", bob)
    print("PASS shared workspace, real MCP, old and new Web sessions, owner-scoped results")

    browser = bridge["Browser"](owner, post, web, "first")
    fields = dict(workspace_id="w", platforms=["dy"])
    if not fresh:
        preview = cli("preview", expanded)
        assert len(preview["missing"]) == 2
        assert {(r["source"], r["operation"]) for r in preview["missing"]} == {("bridge", STATUS), ("bridge", RECEIPT)}
        pending = submit(expanded, 1, "bridge")
        assert pending["current"]["version"] == 1 and pending["pending"]["version"] == 2
        assert browser.read("status", 403, **fields) == "forbidden"
        jobs("b", bob)
        decision = approve(preview, 2)
        assert installed() == old
        print("PASS two new Bridge grants, no extra network or plugin approval")
    assert browser.read("workspaces")["items"] == [{"id": "w", "name": "Test"}]
    proof = browser.proof(CATALOG)
    assert browser.read("status", headers=proof, **fields)["items"][0]["state"] == "none"
    assert browser.read("status", 401, headers=proof, **fields) == "invalid_connection"
    intent, site = bridge["authorize"](sql, "a", browser.browser_id)
    active, = browser.read("status", **fields)["items"]
    assert active["state"] == "active" and active["current"]["credential_id"] == site
    assert not active["execution"]["ready"] and not active["actions"]
    others = [bridge["Browser"](desktop, post, web, name) for desktop, name in ((owner, "second"), (viewer, "third"))]
    for reference in (dict(intent_id=intent), dict(credential_id=site)):
        query = dict(workspace_id="w", platform="dy", **reference)
        assert browser.read("receipt", **query)["receipt"] == active["current"]
        for other in others:
            assert other.read("status", **fields)["items"][0]["state"] == "none"
            assert other.read("receipt", 404, **query) == "not_found"
    for outer in (STATUS, "list_crawl_jobs"):
        headers = {**browser.proof(CATALOG), "X-Bridge-Launch-ID": browser.id,
                   "X-Workspace-ID": "w", "X-Service-Operation": outer}
        post(CATALOG, dict(operation="list_crawl_jobs", arguments={}), 403, headers=headers)
    print("PASS DPoP replay denial, two exact receipts, user, browser and source isolation")

    def toggle(enabled):
        current, = request(cp, "/api/plugins/admin/list", auth=admin)
        cmd = dict(enabled=enabled, expected_revision=current["revision"])
        updated = request(cp, "/api/plugins/admin/" + current["id"], 200, "PATCH", admin, cmd)
        assert updated["enabled"] == enabled and updated["selected"]

    toggle(False)
    panel(bob, status=403)
    browser.read("status", 403, **fields)
    agent()
    toggle(True)
    assert browser.read("receipt", **query)["receipt"] == active["current"]

    def revoke(source, operation):
        state = request(cp, REVIEW, auth=admin)
        rule, = [r for r in state["current"]["rules"] if r.get("source") == source and
                 r.get("method") == "POST" and r.get("operation") == operation]
        cmd = dict(action="revoke", request_id="revoke-" + source,
                   expected_revision=state["policy_revision"], remove=[rule])
        request(ip, REGISTRATIONS + "/" + SERVICE, 200, "POST", admin, cmd)
        return rule

    removed = revoke("bridge", RECEIPT)
    assert browser.read("receipt", 403, **query) == "forbidden"
    assert submit(spec, 0, "initial")["current"]["version"] == decision["version"]
    if not fresh:
        assert submit(expanded, 1, "bridge")["current"]["version"] == 2
    request(cp, REVIEW + "/approve", 200, "POST", admin, decision)
    assert cli("status")["missing"] == [removed]
    assert browser.read("receipt", 403, **query) == "forbidden"
    assert browser.read("status", **fields)["items"][0]["current"] == active["current"]
    assert installed() == old
    agent()
    jobs("b", bob)
    # GET hints and the still-enabled legacy policy must not authorize a
    # POST after its own permission was removed from the live registration.
    revoke("panel", "list_crawl_jobs")
    assert "list_crawl_jobs" in panel(bob)["operations"]
    panel(bob, "list_crawl_jobs", 403)
    assert panel(bob, CAPABILITY)["data"]["items"] == []
    agent()
    assert sql("SELECT count(*) FROM jobs", "crawler") == "2"
    assert sql("SELECT count(*) FROM credentials", "crawler") == "1"
    assert not Path(tmp, "crawler.key").exists() and not Path(tmp, "jobs").exists()
    print("PASS panel suspension, independent revocation, stale submissions and approvals, remaining reads")


if __name__ == "__main__":
    if not __debug__:
        raise RuntimeError("Python assertions are required")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fresh", action="store_true", help="Publish all read-only scopes directly without v1")
    args = parser.parse_args()
    os.chdir(INFRA)
    env = {k: os.environ[k] for k in ("PATH", "HOME", "USER", "GOCACHE", "GOPATH", "TMPDIR") if k in os.environ}
    with patch.dict(os.environ, env, clear=True), ExitStack() as stack:
        check(stack, stack.enter_context(tempfile.TemporaryDirectory(prefix="crawler-v2-")), args.fresh)
