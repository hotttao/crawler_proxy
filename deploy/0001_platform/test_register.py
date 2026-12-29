"""Offline provider checks. The Infra CLI is mocked, even for --apply."""

import contextlib
from hashlib import sha256
import importlib.util
import io
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location("register", Path(__file__).with_name("register.py"))
register = importlib.util.module_from_spec(spec)
spec.loader.exec_module(register)

SOURCE = ["--service-origin", "http://172.20.0.1:8023"]
PLUGIN = ["--plugin", "--version", "1.2.3-rc+1"]
PLATFORM = "http://127.0.0.1:18000"
SCRIPT = b'window.tos.registerPanel({id:"media-crawler",base:"/_saas/media-crawler"})'
SECRETS = {"REGISTRATION_TOKEN": "registration-secret", "PLUGIN_ADMIN_TOKEN": "plugin-secret",
           "USER_TOKEN": "user-secret"}


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        self.enterContext(patch.dict(os.environ, SECRETS, clear=True))
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        for name in ("service.yaml", "service-panel.yaml"):
            (self.root / name).write_bytes((register.ROOT / name).read_bytes())
        self.enterContext(patch.object(register, "ROOT", self.root))
        self.bundle = self.root / register.BUNDLE
        self.bundle.parent.mkdir()
        self.bundle.write_bytes(SCRIPT)
        self.cli = self.enterContext(patch.object(register.subprocess, "run"))
        self.cli.return_value.returncode = 0

    def invoke(self, *args, status=0):
        output = io.StringIO()
        with contextlib.redirect_stdout(output), contextlib.redirect_stderr(output):
            try:
                code = register.main([*SOURCE, *args])
            except SystemExit as exc:
                code = exc.code
        for value in SECRETS.values():
            self.assertNotIn(value, output.getvalue())
        self.assertEqual(code, status, output.getvalue())

    def test_preview_and_archive(self):
        for index, flags in enumerate(([], PLUGIN)):
            directory = self.root / f"release{index}"
            self.invoke(*flags, "--release-dir", str(directory))
            manifest = directory / "service.yaml"
            self.cli.assert_called_with(
                ["infra", "service", "apply", "-f", str(manifest), "--dry-run"],
                env={"PLATFORM_URL": ""}, check=False)
            yaml = manifest.read_text()
            self.assertIn("id: media-crawler\n", yaml)
            self.assertIn("url: http://172.20.0.1:8023/mcp\n", yaml)
            self.assertIn("description: 用 list_crawl_capabilities 查询当前可用的采集平台、操作和执行器就绪状态。"
                          "Agent 仅能查询公开能力，不能读取个人任务、结果或发起采集。\n", yaml)
            for value in ["example.com", *SECRETS.values(), str(self.root)]:
                self.assertNotIn(value, yaml)
            checks = f"{sha256(manifest.read_bytes()).hexdigest()}  service.yaml\n"
            if flags:
                digest = sha256(SCRIPT).hexdigest()
                self.assertEqual((directory / register.BUNDLE).read_bytes(), SCRIPT)
                self.assertIn("saas_url: http://172.20.0.1:8023/v1\nui_panel: media-crawler\n", yaml)
                self.assertIn('plugin:\n  id: media-crawler-web\n  version: "1.2.3-rc+1"\n'
                              '  lazy: true\n  bundle: ./dist/media-crawler.js\n'
                              f'  sha256: "{digest}"\n', yaml)
                checks = f"{digest}  dist/media-crawler.js\n" + checks
            else:
                self.assertFalse((directory / "dist").exists())
                for field in ("plugin:", "saas_url:", "ui_panel:"):
                    self.assertNotIn(field, yaml)
            self.assertEqual((directory / "SHA256SUMS").read_text(), checks)

    def test_no_overwrite_or_rebuild(self):
        release = self.root / "saved"
        args = [*PLUGIN, "--release-dir", str(release)]
        self.invoke(*args)
        self.bundle.write_bytes(SCRIPT + b"// changed")
        self.invoke(*args, "--platform-url", PLATFORM, "--apply", status=1)
        self.assertEqual((release / register.BUNDLE).read_bytes(), SCRIPT)
        self.cli.assert_called_once()

    def test_only_pass_required_credentials(self):
        os.environ.update(PLATFORM_URL=PLATFORM, INFRA_CLI="/opt/Infra CLI/infra")
        for flags, upload in (([], False), (PLUGIN, True), ([*PLUGIN, "--spec-only"], False)):
            self.cli.reset_mock()
            self.invoke("--apply", *flags)
            self.cli.assert_called_once()
            command, = self.cli.call_args.args
            self.assertEqual(command[:4], ["/opt/Infra CLI/infra", "service", "apply", "-f"])
            self.assertFalse(Path(command[4]).parent.exists())
            self.assertEqual(command[5:], ["--spec-only"] if "--spec-only" in flags else [])
            expected = {"REGISTRATION_TOKEN": SECRETS["REGISTRATION_TOKEN"], "PLATFORM_URL": PLATFORM}
            if upload:
                expected["PLUGIN_ADMIN_TOKEN"] = SECRETS["PLUGIN_ADMIN_TOKEN"]
            self.assertEqual(self.cli.call_args.kwargs["env"], expected)
            for value in SECRETS.values():
                self.assertNotIn(value, repr(command))

    def test_no_retry_or_secret_output(self):
        self.cli.return_value.returncode = 7
        self.invoke(*PLUGIN, "--platform-url", PLATFORM, "--apply", status=7)
        self.cli.assert_called_once()
        self.cli.side_effect = OSError(SECRETS["REGISTRATION_TOKEN"])
        self.invoke(*PLUGIN, status=1)
        self.invoke("--token", SECRETS["PLUGIN_ADMIN_TOKEN"], status=2)
        self.invoke("--apply=" + SECRETS["USER_TOKEN"], status=2)

    def test_origins(self):
        for bad in ("https://crawler.example.com", "https://EXAMPLE.com.", "http://service.test",
                    "https://name:pass@host.test", "https://host.test/path", "https://host.test?q",
                    "https://host.test#frag", "https://host.test\n", "https://host.test:65536",
                    "http://[::1]invalid", "file:///tmp", "http://172.20.0.1:8023"):
            with self.subTest(bad=bad), self.assertRaises(register.ReleaseError):
                register.origin(bad)
        for bad in ("http://169.254.169.254:8023", "http://10.0.0.1:80", "http://8.8.8.8:8023"):
            with self.subTest(bad=bad), self.assertRaises(register.ReleaseError):
                register.origin(bad, service=True)
        self.assertEqual(register.origin("http://[::1]:9090/"), "http://[::1]:9090")
        self.assertEqual(register.origin("https://Crawler.test:443"), "https://crawler.test")
        self.assertEqual(register.origin("http://127.0.0.1"), "http://127.0.0.1")

    def test_invalid_release_options(self):
        for flags in (["--plugin"], ["--version", "v1"], ["--plugin", "--version", "v1\nunsafe"],
                      ["--plugin", "--version", "x" * 65], ["--spec-only"], ["--apply"]):
            self.invoke(*flags, status=1)
        self.cli.assert_not_called()

    def test_reject_template_drift_and_unexpected_bundles(self):
        panel = self.root / "service-panel.yaml"
        original = panel.read_text()
        for bad in (original + "hooks:\n  on_delete: https://other.test\n",
                    original.replace("media-crawler-web", "other"), original.replace("/v1\nui", "/api\nui"),
                    original.replace("ui_panel: media-crawler", "ui_panel: other")):
            panel.write_text(bad)
            self.invoke(*PLUGIN, status=1)
        panel.write_text(original)
        for data in (b"", b"invalid", SCRIPT.replace(b'id:"media-crawler"', b'id:"other"')):
            self.bundle.write_bytes(data)
            self.invoke(*PLUGIN, status=1)
        self.bundle.write_bytes(SCRIPT)
        self.bundle.rename(self.root / "other")
        self.bundle.symlink_to(self.root / "other")
        self.invoke(*PLUGIN, status=1)
        self.cli.assert_not_called()
        self.invoke()


if __name__ == "__main__":
    unittest.main()
