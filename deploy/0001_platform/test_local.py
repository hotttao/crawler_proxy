"""Loopback only. No Docker network, Infra installation or credentials required."""
from contextlib import redirect_stderr
import http.client
import http.server
import importlib.util
import io
import ipaddress
import json
import os
from pathlib import Path
import socket
import tempfile
import threading
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("crawler_local", Path(__file__).with_name("local.py"))
local = importlib.util.module_from_spec(spec)
spec.loader.exec_module(local)
GATEWAY = "172.20.0.1/16"
HOST = "172.20.0.1:8023"


class Backend(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def respond(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        self.server.calls.append((self.command, self.path, self.headers, body))
        code, data = self.server.response
        self.send_response(code)
        self.send_header("Set-Cookie", "secret")
        self.send_header("Location", "http://example.invalid")
        self.send_header("Content-Length", str(len(data) + self.server.extra))
        self.end_headers()
        self.wfile.write(data)

    do_GET = do_POST = respond


class BridgeTest(unittest.TestCase):
    def start(self, handler):
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
        thread = threading.Thread(target=server.serve_forever, args=(0.01,))
        thread.start()
        self.addCleanup(server.server_close)
        self.addCleanup(thread.join)
        self.addCleanup(server.shutdown)
        return server

    def setUp(self):
        self.backend = self.start(Backend)
        self.backend.calls = []
        self.backend.response = 200, b'{"ok":true}'
        self.backend.extra = 0
        self.bridge = self.start(local.Local)
        self.bridge.network = ipaddress.IPv4Network("127.0.0.0/8")
        self.bridge.authority = HOST
        upstream = patch.object(local, "UPSTREAM", self.backend.server_address)
        upstream.start()
        self.addCleanup(upstream.stop)

    def request(self, route, status, *headers, host=HOST, body=b""):
        lines = [f"{route} HTTP/1.1", f"Host: {host}", *headers, "", ""]
        with socket.create_connection(self.bridge.server_address, timeout=3) as sock:
            sock.sendall("\r\n".join(lines).encode() + body)
            sock.shutdown(socket.SHUT_WR)
            with http.client.HTTPResponse(sock) as res:
                res.begin()
                data = res.read()
                self.assertEqual(res.status, status, route)
                self.assertEqual(res.getheader("Cache-Control"), "no-store")
                self.assertIsNone(res.getheader("Location"))
                self.assertIsNone(res.getheader("Set-Cookie"))
                self.assertNotIn(b"secret", data)
                return data

    def test_allowed_requests(self):
        for method, path in (("GET", "/v1/me"), ("POST", "/v1/catalog"), ("POST", "/mcp")):
            body = b"{}" if method == "POST" else b""
            data = self.request(f"{method} {path}", 200, "Authorization: Bearer secret",
                                "Content-Type: application/json", f"Content-Length: {len(body)}",
                                "Cookie: secret", "X-Workspace-ID: forged", "X-Session-Token: secret",
                                "X-Platform-Caller: forged", body=body)
            self.assertEqual(data, self.backend.response[1])
            verb, target, h, received = self.backend.calls.pop()
            self.assertEqual((verb, target, received), (method, path, body))
            self.assertEqual(h["Authorization"], "Bearer secret")
            self.assertEqual(h["Content-Type"], "application/json")
            self.assertEqual(h["Host"], "127.0.0.1:" + str(self.backend.server_port))
            for key in ("Cookie", "X-Workspace-ID", "X-Session-Token", "X-Platform-Caller"):
                self.assertNotIn(key, h)

    def test_bridge_body_preserves_signed_bytes(self):
        body = b'{ "operation" : "list_crawl_site_statuses", "arguments": {"platforms":["dy"]} }\n'
        self.request("POST /v1/catalog", 200, "Authorization: Bearer service-token",
                     "Content-Type: application/json", f"Content-Length: {len(body)}",
                     "DPoP: proof", "X-Service-Operation: ignored", "X-Bridge-Launch-ID: ignored",
                     body=body)
        _, _, headers, received = self.backend.calls.pop()
        self.assertEqual(received, body)
        self.assertEqual(headers["Authorization"], "Bearer service-token")
        for name in ("DPoP", "X-Service-Operation", "X-Bridge-Launch-ID"):
            self.assertNotIn(name, headers)

    def test_exact_routes_and_source(self):
        with redirect_stderr(io.StringIO()) as log:
            for route in ("GET /mcp", "POST /v1/me", "GET /v1/catalog", "GET /v1/jobs",
                          "POST /v1/credentials/xhs", "POST /oauth/token", "POST //mcp",
                          "GET /.well-known/oauth-authorization-server", "GET /health",
                          "POST /mcp/", "POST /mcp?secret", "POST /%6dcp", "POST /x/../mcp"):
                self.request(route, 404)
            self.request("PUT /v1/credentials/xhs", 501)
            self.request("GET /v1/me", 403, "Origin: null")
            self.request("GET /v1/me", 403, host="localhost:8023")
            self.request("GET /v1/me", 403, f"Host: {HOST}")
            self.bridge.network = local.bridge(GATEWAY).network
            self.request("GET /v1/me", 403, "X-Forwarded-For: 172.20.0.5")
        self.assertNotIn("secret", log.getvalue())
        self.assertFalse(self.backend.calls)

    def test_bad_framing(self):
        for headers in (("Authorization: secret", "authorization: other"),
                        ("Authorization: secret", " folded"),
                        ("Content-Length: 0", "Content-Length: 1"),
                        ("Content-Length: 1",), ("Content-Length: -1",),
                        ("Transfer-Encoding: chunked",), ("Content-Encoding: gzip",)):
            self.request("POST /mcp", 400, *headers)
        self.request("POST /mcp", 413, f"Content-Length: {local.MAX_BYTES + 1}")
        self.request("GET /v1/me", 400, "Content-Length: 1", body=b"x")
        self.assertFalse(self.backend.calls)

    def test_backend_status_and_failures(self):
        for code in (202, 401, 403, 503):
            self.backend.response = code, b""
            self.assertEqual(self.request("POST /mcp", code), b"")
        self.backend.response = 302, b"secret"
        self.request("GET /v1/me", 502)
        self.backend.response = 200, b"x" * (local.MAX_BYTES + 1)
        self.request("GET /v1/me", 502)
        self.backend.response = 200, b"secret"
        self.backend.extra = 3
        self.request("GET /v1/me", 502)


class CommandTest(unittest.TestCase):
    def test_gateway_and_arguments(self):
        with patch.object(local, "release") as release, patch.object(http.server, "ThreadingHTTPServer") as start:
            for value in ("172.20.0.1", "172.20.0.0/16", "172.20.255.255/16", "172.20.0.1/8",
                          "127.0.0.1/8", "8.8.8.8/24", "0.0.0.0/0", "::1/128"):
                with redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                    local.main(["preview", "--gateway", value])
            for extra in (["--apply"], ["--token", "secret"], ["--plugin"], ["--platform-url", "secret"]):
                with redirect_stderr(io.StringIO()) as log, self.assertRaises(SystemExit):
                    local.main([*extra, "serve", "--gateway", GATEWAY])
                self.assertNotIn("secret", log.getvalue())
            release.assert_not_called()
            start.assert_not_called()
            with patch("builtins.print"):
                local.main(["serve", "--gateway", GATEWAY])
            start.assert_called_once_with(("172.20.0.1", 8023), local.Local)
            self.assertEqual(local.UPSTREAM, ("127.0.0.1", 8023))

    def test_release_subprocess(self):
        env = {"INFRA_CLI": "/fake/infra", "REGISTRATION_TOKEN": "secret-registration",
               "PLUGIN_ADMIN_TOKEN": "secret-plugin", "PLATFORM_URL": "https://example.invalid"}
        with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, env):
            script = Path(tmp) / "register.py"
            output = Path(tmp) / "result.json"
            script.write_text(f"""import json, os, sys
with open({str(output)!r}, 'w') as f:
    json.dump([sys.argv[1:], [k for k in {list(env)!r} if os.getenv(k)]], f)
sys.exit(7)
""")
            plugin = ["--plugin", "--version", "1.0.0", "--release-dir", "new dir"]
            for action, opts, credentials in (
                ("preview", plugin, []),
                ("publish", [], ["REGISTRATION_TOKEN"]),
                ("publish", plugin, ["REGISTRATION_TOKEN", "PLUGIN_ADMIN_TOKEN"]),
                ("publish", plugin + ["--spec-only"], ["REGISTRATION_TOKEN"]),
            ):
                with patch.object(local, "REGISTER", script):
                    self.assertEqual(local.main([action, "--gateway", GATEWAY, *opts]), 7)
                argv, inherited = json.loads(output.read_text())
                expected = ["--service-origin", "http://" + HOST, "--platform-url", "http://127.0.0.1:18000"]
                if opts:
                    expected.extend(["--plugin", "--version=1.0.0", "--release-dir=new dir"])
                if "--spec-only" in opts:
                    expected.append("--spec-only")
                if action == "publish":
                    expected.append("--apply")
                self.assertEqual(argv, expected)
                self.assertEqual(inherited, ["INFRA_CLI", *credentials])


if __name__ == "__main__":
    unittest.main()
