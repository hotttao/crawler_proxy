"""Relay Media Crawler on a Docker network. preview/publish are v1 only. For v2 use prepare.py and infra service."""
import argparse
import http.client
import http.server
import ipaddress
import os
from pathlib import Path
import subprocess
import sys

PORT = 8023
UPSTREAM = ("127.0.0.1", PORT)
PLATFORM = "http://127.0.0.1:18000"
REGISTER = Path(__file__).resolve().with_name("register.py")
ROUTES = {("POST", "/mcp"), ("GET", "/v1/me"), ("POST", "/v1/catalog")}
HEADERS = ("Authorization", "Content-Type", "Accept", "Mcp-Protocol-Version")
MAX_BYTES = 1 << 20  # Matches the Go handler's request and catalog page limits.


def bridge(raw):
    ranges = ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")
    addr = ipaddress.IPv4Interface(raw)
    if ("/" not in raw or not any(addr.network.subnet_of(ipaddress.ip_network(r)) for r in ranges)
            or addr.ip in (addr.network.network_address, addr.network.broadcast_address)):
        raise argparse.ArgumentTypeError("Expected a host on one private Docker network")
    return addr


class Local(http.server.BaseHTTPRequestHandler):
    timeout = 35

    def log_message(self, *args):
        # The request line may contain a credential, including on rejected routes.
        pass

    def send_error(self, code, message=None, explain=None):
        # Avoid reflecting arbitrary request text from the HTTP parser.
        self.reply(code, b'{"error":"bridge_request_failed"}')

    def reply(self, status, body):
        self.close_connection = True
        self.send_response(status)
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def relay(self):
        # The stdlib normalizes leading double slashes. Check the original target too.
        if (self.command, self.path) not in ROUTES or self.requestline.split()[1] != self.path:
            return self.send_error(404)
        h = self.headers
        if (ipaddress.IPv4Address(self.client_address[0]) not in self.server.network
                or h.get_all("Host") != [self.server.authority] or "Origin" in h):
            return self.send_error(403)
        if ("Transfer-Encoding" in h or "Content-Encoding" in h or h.defects
                or any(len(h.get_all(k, [])) > 1 for k in (*HEADERS, "Content-Length"))):
            return self.send_error(400)
        headers = {k: h[k] for k in HEADERS if k in h}
        if any(not value.isascii() or "\r" in value or "\n" in value for value in headers.values()):
            return self.send_error(400)
        size = h.get("Content-Length", "0")
        if not size.isascii() or not size.isdecimal():
            return self.send_error(400)
        if len(size) > 8 or int(size) > MAX_BYTES:
            return self.send_error(413)
        if self.command == "GET" and int(size):
            return self.send_error(400)
        body = self.rfile.read(int(size))
        if len(body) != int(size):
            return self.send_error(400)

        # Fixed loopback target. The backend verifies the signed grant and operation.
        conn = http.client.HTTPConnection(*UPSTREAM, timeout=32)
        try:
            conn.request(self.command, self.path, body, headers)
            res = conn.getresponse()
            if not (200 <= res.status < 300 or 400 <= res.status < 600):
                return self.send_error(502)
            data = res.read(MAX_BYTES + 1)
            if len(data) > MAX_BYTES or res.length:
                return self.send_error(502)
        except (OSError, ValueError, http.client.HTTPException):
            return self.send_error(502)
        finally:
            conn.close()
        self.reply(res.status, data)

    do_GET = do_POST = relay


def release(args, authority):
    command = [sys.executable, "-IB", str(REGISTER), "--service-origin", "http://" + authority,
               "--platform-url", PLATFORM]
    if args.plugin:
        command.append("--plugin")
    if args.version is not None:
        command.append("--version=" + args.version)
    if args.release_dir is not None:
        command.append("--release-dir=" + args.release_dir)
    if args.spec_only:
        command.append("--spec-only")
    inherit = ["PATH", "INFRA_CLI"]
    if args.action == "publish":
        command.append("--apply")
        inherit.append("REGISTRATION_TOKEN")
        if args.plugin and not args.spec_only:
            inherit.append("PLUGIN_ADMIN_TOKEN")
    env = {key: os.environ[key] for key in inherit if key in os.environ}
    return subprocess.run(command, env=env, check=False).returncode


class Parser(argparse.ArgumentParser):
    def error(self, message):
        # argparse can include the value of a misplaced token in an error.
        self.print_usage(sys.stderr)
        self.exit(2, "Invalid arguments. Use a private Docker gateway IPv4/prefix and supply tokens via environment only.\n")


def main(argv=None):
    cli = Parser(description=__doc__, allow_abbrev=False)
    cli.add_argument("action", choices=("serve", "preview", "publish"))
    cli.add_argument("--gateway", type=bridge, required=True, help="Docker gateway IPv4/prefix")
    cli.add_argument("--plugin", action="store_true", help="Include the workspace panel")
    cli.add_argument("--version", help="Reviewed plugin version, required with --plugin")
    cli.add_argument("--release-dir", help="Archive the release in a new directory")
    cli.add_argument("--spec-only", action="store_true", help="Reference an already installed plugin")
    args = cli.parse_args(argv)
    authority = f"{args.gateway.ip}:{PORT}"
    if args.action != "serve":
        return release(args, authority)
    if args.plugin or args.version is not None or args.release_dir is not None or args.spec_only:
        cli.exit(2, "Release options only apply to preview and publish.\n")
    with http.server.ThreadingHTTPServer((str(args.gateway.ip), PORT), Local) as server:
        server.network = args.gateway.network
        server.authority = authority
        print(f"Serving http://{authority} for {server.network}", flush=True)
        server.serve_forever()


if __name__ == "__main__":
    try:
        sys.exit(main())
    except OSError:
        sys.exit("Cannot start the bridge or release process. Check the Docker gateway and port.")
    except KeyboardInterrupt:
        sys.exit(130)
