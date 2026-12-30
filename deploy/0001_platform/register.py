#!/usr/bin/env python3
"""Legacy ServiceSpec v1 release only. For v2 use prepare.py and infra service."""

import argparse
from contextlib import nullcontext
from hashlib import sha256
import ipaddress
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit


ROOT = Path(__file__).resolve().parent
BUNDLE = "dist/media-crawler.js"
MAX_BUNDLE = 20 << 20
BRIDGES = tuple(map(ipaddress.ip_network, ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")))


class ReleaseError(Exception):
    """Safe to print, even if a supplied argument contained a credential."""


class Parser(argparse.ArgumentParser):
    def error(self, message):
        self.print_usage(sys.stderr)
        self.exit(2, "Invalid arguments. Supply credentials through environment variables only.\n")


def origin(raw, *, service=False):
    """Accept HTTPS, local loopback, and the crawler's private Docker bridge."""
    if not raw.isascii() or re.search(r"[\s\x00-\x1f\x7f@?#%\\]", raw):
        raise ReleaseError("Invalid origin")
    try:
        url = urlsplit(raw)
        host, port = url.hostname, url.port
    except ValueError:
        raise ReleaseError("Invalid origin") from None
    if not host or url.path not in ("", "/") or port == 0:
        raise ReleaseError("Expected an origin without a path")
    if not re.fullmatch(r"(?:\[[0-9a-fA-F:.]+\]|[a-zA-Z0-9.-]+)(?::[0-9]+)?", url.netloc):
        raise ReleaseError("Invalid host or port")
    local = host == "localhost"
    try:
        ip = ipaddress.ip_address(host)
    except ValueError:
        if len(host) > 253 or not all(
            re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?", label)
            for label in host.split(".")
        ):
            raise ReleaseError("Invalid host") from None
        if host == "example.com" or host.endswith(".example.com"):
            raise ReleaseError("Replace the example.com placeholder") from None
    else:
        local = ip.is_loopback or (service and port == 8023 and any(ip in net for net in BRIDGES))
        host = f"[{ip}]" if ip.version == 6 else str(ip)
    if url.scheme != "https" and not (url.scheme == "http" and local):
        raise ReleaseError("HTTPS required except for loopback or a local crawler bridge")
    default = 443 if url.scheme == "https" else 80
    return f"{url.scheme}://{host}" + (f":{port}" if port and port != default else "")


def valid_version(version):
    return re.fullmatch(r"[A-Za-z0-9._+-]{1,64}", version) is not None


def read_bundle(path):
    if not path.is_file() or path.resolve() != path:
        raise ReleaseError("Build a local plugin with npm --prefix ui_crawler run build:plugin")
    with path.open("rb") as stream:
        bundle = stream.read(MAX_BUNDLE + 1)
    if not 0 < len(bundle) <= MAX_BUNDLE:
        raise ReleaseError("Plugin bundle must be nonempty and at most 20 MiB")
    # A build mix-up check, not a substitute for administrator review.
    if (b"window.tos" not in bundle or b"/_saas/media-crawler" not in bundle or
            not re.search(rb"""registerPanel\(\s*\{\s*id\s*:\s*["']media-crawler["']""", bundle)):
        raise ReleaseError("Expected the media-crawler workspace panel bundle")
    return bundle


def render(service, version):
    # Only render our two checked-in declarations. Reject added targets or
    # changed panel ownership before handing the artifact to the Infra CLI.
    template = (ROOT / "service.yaml").read_text(encoding="utf-8")
    shape = (
        r"apiVersion: nap\.service/v1\nid: media-crawler\nlabel: Media Crawler\n"
        r"description: [\w ，、。.\-]+\ngroup: Tools\nmcp:\n"
        r"  url: https://crawler\.example\.com/mcp\n"
    )
    if not re.fullmatch(shape, template):
        raise ReleaseError("Unexpected Media Crawler ServiceSpec template")
    files = {}
    if version is not None:
        panel = (ROOT / "service-panel.yaml").read_text(encoding="utf-8")
        expected = (
            "saas_url: https://crawler.example.com/v1\nui_panel: media-crawler\n"
            'plugin:\n  id: media-crawler-web\n  version: "1.0.0"\n'
            f"  lazy: true\n  bundle: ./{BUNDLE}\n"
        )
        if panel != template + expected:
            raise ReleaseError("Unexpected Media Crawler panel template")
        bundle = read_bundle(ROOT / BUNDLE)
        files[BUNDLE] = bundle
        template = panel.replace('version: "1.0.0"', f'version: "{version}"')
        template += f'  sha256: "{sha256(bundle).hexdigest()}"\n'
    files["service.yaml"] = template.replace("https://crawler.example.com", service).encode()
    return files


def write_files(root, files):
    checksums = []
    for name, data in files.items():
        path = root / name
        path.parent.mkdir(exist_ok=True)
        path.write_bytes(data)
        checksums.append(f"{sha256(data).hexdigest()}  {name}\n")
    (root / "SHA256SUMS").write_text("".join(checksums), encoding="ascii")


def release(args):
    service = origin(args.service_origin, service=True)
    platform = origin(args.platform_url) if args.platform_url or args.apply else ""
    if args.plugin != (args.version is not None) or (
        args.plugin and not valid_version(args.version)
    ):
        raise ReleaseError("Use --plugin together with --version and a valid plugin version")
    if args.spec_only and not args.plugin:
        raise ReleaseError("Use --spec-only with --plugin and --version to preserve the panel")

    files = render(service, args.version)
    inherit = ["PATH", "SSL_CERT_FILE", "SSL_CERT_DIR"]
    if args.apply:
        inherit.append("REGISTRATION_TOKEN")
        if args.plugin and not args.spec_only:
            inherit.append("PLUGIN_ADMIN_TOKEN")
    env = {name: os.environ[name] for name in inherit if name in os.environ}
    env["PLATFORM_URL"] = platform

    if args.release_dir:
        args.release_dir.mkdir(mode=0o700)
        directory = nullcontext(args.release_dir)
    else:
        directory = tempfile.TemporaryDirectory(prefix="media-crawler-")
    with directory as folder:
        root = Path(folder)
        write_files(root, files)
        command = [os.environ.get("INFRA_CLI", "infra"), "service", "apply", "-f", str(root / "service.yaml")]
        if not args.apply:
            command.append("--dry-run")
        if args.spec_only:
            command.append("--spec-only")
        # Preserve Infra's JSON receipt and exit code, including partial failure.
        return subprocess.run(command, env=env, check=False).returncode


def main(argv=None):
    cli = Parser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--service-origin", required=True, help="Crawler origin hosting /mcp and /v1")
    cli.add_argument("--platform-url", default=os.environ.get("PLATFORM_URL", ""), help="Infra origin")
    cli.add_argument("--plugin", action="store_true", help="Include the workspace panel. Omit for MCP only")
    cli.add_argument("--version", help="Plugin version, required with --plugin")
    cli.add_argument("--release-dir", type=Path, help="Keep artifacts and checksums in a new directory")
    cli.add_argument("--apply", action="store_true", help="Publish instead of running an offline preview")
    cli.add_argument("--spec-only", action="store_true", help="Reference a previously installed plugin")
    args = cli.parse_args(argv)
    try:
        return release(args)
    except ReleaseError as exc:
        print(f"Release failed. {exc}", file=sys.stderr)
    except FileExistsError:
        print("Use a new release directory. Existing releases cannot be overwritten.", file=sys.stderr)
    except (OSError, UnicodeError, RuntimeError):
        print("Check the release files, destination and Infra executable (INFRA_CLI).", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
