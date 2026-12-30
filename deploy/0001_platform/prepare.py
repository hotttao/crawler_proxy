#!/usr/bin/env python3
"""Archive a read-only ServiceSpec v2 release offline. Publish with infra service."""

from hashlib import sha256
import importlib.util
import json
from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parent
# Isolated Python (-I) excludes the script directory from the import path.
spec = importlib.util.spec_from_file_location("register", ROOT / "register.py")
register = importlib.util.module_from_spec(spec)
spec.loader.exec_module(register)

CAPABILITIES = "list_crawl_capabilities"
PANEL = [CAPABILITIES, "list_crawl_jobs", "get_crawl_jobs", "list_crawl_results"]
ACCESS = [
    {"source": "agent", "operations": [CAPABILITIES]},
    {"source": "panel", "method": "GET", "path": "/v1/me", "operations": ["session.read", *PANEL]},
    {"source": "panel", "method": "POST", "path": "/v1/catalog", "operations": PANEL},
    {"source": "bridge", "method": "POST", "path": "/v1/catalog",
     "operations": ["list_crawl_site_statuses", "get_crawl_site_receipt"]},
]


def unique_keys(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise register.ReleaseError("Duplicate field in ServiceSpec template")
    return obj


def template():
    # Restrict the provider template to YAML's JSON subset. Validate the complete
    # scope before filtering so an unexpected source can never reach a release.
    raw = (ROOT / "service-v2.yaml").read_text(encoding="utf-8")
    try:
        doc = json.loads(raw, object_pairs_hook=unique_keys)
    except ValueError:
        raise register.ReleaseError("Invalid ServiceSpec template") from None
    description = doc.get("description") if isinstance(doc, dict) else None
    if not isinstance(description, str) or not description.strip() or len(description) > 1024:
        raise register.ReleaseError("Expected a Media Crawler service description")
    if doc != {
        "apiVersion": "nap.service/v2", "id": "media-crawler", "label": "Media Crawler",
        "description": description, "group": "Tools",
        "mcp": {"url": "https://crawler.example.com/mcp"},
        "saas_url": "https://crawler.example.com/v1", "ui_panel": "media-crawler",
        "plugin": {"id": "media-crawler-web", "version": "1.0.0",
                   "lazy": True, "bundle": "./" + register.BUNDLE},
        "access": ACCESS,
    } or doc["plugin"]["lazy"] is not True:
        raise register.ReleaseError("Unexpected Media Crawler identity, target, plugin or read-only access")
    return doc


def prepare(args):
    service = register.origin(args.service_origin, service=True)
    if not register.valid_version(args.version):
        raise register.ReleaseError("Invalid plugin version")
    doc = template()
    bundle = register.read_bundle(ROOT / register.BUNDLE)
    doc["mcp"]["url"] = service + "/mcp"
    doc["saas_url"] = service + "/v1"
    doc["plugin"].update(version=args.version, sha256=sha256(bundle).hexdigest())
    if not args.bridge:
        doc["access"] = [row for row in doc["access"] if row["source"] != "bridge"]
    manifest = (json.dumps(doc, ensure_ascii=False, indent=2) + "\n").encode()
    args.release_dir.mkdir(mode=0o700)
    register.write_files(args.release_dir, {register.BUNDLE: bundle, "service.yaml": manifest})


def main(argv=None):
    cli = register.Parser(description=__doc__, allow_abbrev=False)
    cli.add_argument("--service-origin", required=True, help="Crawler origin hosting /mcp and /v1")
    cli.add_argument("--version", required=True, help="Reviewed plugin version")
    cli.add_argument("--release-dir", required=True, type=Path, help="New directory for the complete release")
    cli.add_argument("--bridge", action="store_true", help="Include the two read-only CookieBridge operations")
    args = cli.parse_args(argv)
    try:
        prepare(args)
        return 0
    except register.ReleaseError as exc:
        print(f"Preparation failed. {exc}", file=sys.stderr)
    except FileExistsError:
        print("Use a new release directory. Existing releases cannot be overwritten.", file=sys.stderr)
    except (OSError, UnicodeError, RuntimeError):
        print("Check the service template, panel build and release directory.", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
