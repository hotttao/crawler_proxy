"""Exercise the v2 provider CLI in isolation, without Infra, credentials or a UI build."""

from hashlib import sha256
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


HERE = Path(__file__).resolve().parent
BUNDLE = "dist/media-crawler.js"
SCRIPT = b'window.tos.registerPanel({id:"media-crawler",base:"/_saas/media-crawler"})'
SECRET = "not-for-the-release"


class PrepareTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        for name in ("register.py", "prepare.py", "service-v2.yaml"):
            shutil.copyfile(HERE / name, self.root / name)
        self.template = self.root / "service-v2.yaml"
        self.bundle = self.root / BUNDLE
        self.bundle.parent.mkdir()
        self.bundle.write_bytes(SCRIPT)

    def invoke(self, *flags, name="release", version="1.2.3-rc+1", origin="https://Crawler.test:443/", status=0):
        dest = self.root / name
        result = subprocess.run(
            [sys.executable, "-IB", str(self.root / "prepare.py"), "--service-origin", origin,
             "--version", version, "--release-dir", str(dest), *flags],
            env={"SERVICE_CREDENTIAL": SECRET, "INFRA_CLI": "/missing", "PLATFORM_URL": "invalid"},
            capture_output=True, text=True, check=False,
        )
        self.assertNotIn(SECRET, result.stdout + result.stderr)
        self.assertEqual(result.returncode, status, result.stderr)
        if not status:
            return json.loads((dest / "service.yaml").read_bytes())

    def test_default_archive(self):
        doc = self.invoke()
        dest = self.root / "release"
        self.assertEqual({p.relative_to(dest).as_posix() for p in dest.rglob("*") if p.is_file()},
                         {BUNDLE, "service.yaml", "SHA256SUMS"})
        manifest = (dest / "service.yaml").read_bytes()
        self.assertNotIn(SECRET.encode(), manifest)
        self.assertNotIn(b"example.com", manifest)
        self.assertEqual((dest / BUNDLE).read_bytes(), SCRIPT)
        digest = sha256(SCRIPT).hexdigest()
        self.assertEqual((dest / "SHA256SUMS").read_text(),
                         f"{digest}  {BUNDLE}\n{sha256(manifest).hexdigest()}  service.yaml\n")
        self.assertEqual(doc["apiVersion"], "nap.service/v2")
        self.assertEqual(doc["id"], "media-crawler")
        self.assertEqual(doc["mcp"], {"url": "https://crawler.test/mcp"})
        self.assertEqual(doc["saas_url"], "https://crawler.test/v1")
        self.assertEqual(doc["ui_panel"], "media-crawler")
        self.assertEqual(doc["plugin"], {"id": "media-crawler-web", "version": "1.2.3-rc+1",
                                         "bundle": "./" + BUNDLE, "lazy": True, "sha256": digest})
        panel = ["list_crawl_capabilities", "list_crawl_jobs", "get_crawl_jobs", "list_crawl_results"]
        self.assertEqual(doc["access"], [
            {"source": "agent", "operations": ["list_crawl_capabilities"]},
            {"source": "panel", "method": "GET", "path": "/v1/me", "operations": ["session.read", *panel]},
            {"source": "panel", "method": "POST", "path": "/v1/catalog", "operations": panel},
        ])

    def test_bridge_adds_only_two_queries_and_preserves_display_text(self):
        template = json.loads(self.template.read_bytes())
        template["description"] = "用 list_crawl_capabilities 查询采集能力。"
        self.template.write_text(json.dumps(template))
        origin = "http://172.18.0.1:8023"
        expected = self.invoke(origin=origin)
        expected["access"].append({"source": "bridge", "method": "POST", "path": "/v1/catalog",
                                   "operations": ["list_crawl_site_statuses", "get_crawl_site_receipt"]})
        doc = self.invoke("--bridge", name="expanded", origin=origin)
        self.assertEqual(doc, expected)
        self.assertEqual(doc["description"], template["description"])
        self.assertEqual(doc["mcp"]["url"], origin + "/mcp")

    def test_never_overwrite_release(self):
        original = self.invoke()
        self.bundle.write_bytes(SCRIPT + b"// next")
        self.invoke("--bridge", status=1)
        dest = self.root / "release"
        self.assertEqual(json.loads((dest / "service.yaml").read_bytes()), original)
        self.assertEqual((dest / BUNDLE).read_bytes(), SCRIPT)
        changed = self.invoke(name="next", version="1.2.4")
        self.assertEqual(changed["plugin"]["sha256"], sha256(self.bundle.read_bytes()).hexdigest())

    def test_reject_template_drift_even_when_bridge_omitted(self):
        original = self.template.read_text(encoding="utf-8")
        for before, after in [
            ('"apiVersion":', '"apiVersion": "nap.service/v1", "apiVersion":'),
            ('"mcp":', '"hooks": {"on_delete":"https://other.test"}, "mcp":'),
            ('"media-crawler"', '"other"'), ('"media-crawler-web"', '"other"'),
            ('"lazy": true', '"lazy": 1'), ("./dist/", "../dist/"),
            ("crawler.example.com/mcp", "other.test/mcp"), ("/v1/me", "/v1/*"),
            ('"agent"', '"app"'), ("list_crawl_jobs", "submit_crawl_job"),
            ("get_crawl_site_receipt", "list_crawl_results"),
        ]:
            with self.subTest(before=before):
                self.assertIn(before, original)
                self.template.write_text(original.replace(before, after, 1), encoding="utf-8")
                self.invoke(status=1)
                self.assertFalse((self.root / "release").exists())

    def test_reject_bad_arguments_and_panel(self):
        self.invoke(origin=f"https://{SECRET}@host.test", status=1)
        self.invoke(version="1.0.0\nunsafe", status=1)
        for flag in ("--apply", "--br", "--token=" + SECRET):
            self.invoke(flag, status=2)
        for data in (b"", SCRIPT.replace(b'id:"media-crawler"', b'id:"other"')):
            self.bundle.write_bytes(data)
            self.invoke(status=1)
        self.bundle.unlink()
        self.invoke(status=1)
        other = self.root / "other.js"
        other.write_bytes(SCRIPT)
        self.bundle.symlink_to(other)
        self.invoke(status=1)
        self.assertFalse((self.root / "release").exists())


if __name__ == "__main__":
    unittest.main()
