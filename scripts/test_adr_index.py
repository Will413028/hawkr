import importlib.util
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

_spec = importlib.util.spec_from_file_location(
    "adr_index", Path(__file__).with_name("adr_index.py")
)
ai = importlib.util.module_from_spec(_spec)
sys.modules[_spec.name] = ai
_spec.loader.exec_module(ai)


def make_adr(title: str, status: str, domain: str, revisions: int = 0) -> str:
    lines = [
        f"# {title}",
        "",
        "| 項目 | 值 |",
        "|---|---|",
        f"| 狀態 | {status} |",
        f"| 領域 | {domain} |",
        "| 日期 | 2026-12-01 |",
        "",
        "## 脈絡",
        "text",
        "",
    ]
    for i in range(revisions):
        lines.extend([f"## 修訂：r{i + 1}", "", "body", ""])
    return "\n".join(lines)


ADR_DIR = "docs/" + "adr"
PLAN_DIR = "backend/" + "docs/plans"


class AdrIndexTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        subprocess.run(["git", "init", "-q", str(self.root)], check=True)
        self.write(f"{ADR_DIR}/README.md", "# ADR\n")
        self.write(f"{ADR_DIR}/2026-12-01-active.md", make_adr("Active Decision", "accepted", "architecture"))
        self.write(f"{ADR_DIR}/2026-12-02-old.md", make_adr("Old Decision", "superseded by `2026-12-01-active.md`", "architecture"))
        self.write("AGENTS.md", f"See `{ADR_DIR}/2026-12-01-active.md`.\n")

    def tearDown(self):
        self._tmp.cleanup()

    def write(self, rel: str, text: str):
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
        subprocess.run(["git", "-C", str(self.root), "add", rel], check=True)

    def test_generate_and_check_pass(self):
        self.assertEqual(ai.generate(self.root), 0)
        self.assertEqual(ai.check(self.root, revision_allowlist={}), [])
        index_text = (self.root / ADR_DIR / "index.md").read_text(encoding="utf-8")
        self.assertIn("[Active Decision](2026-12-01-active.md)", index_text)
        self.assertIn("## 已取代（Superseded）", index_text)
        self.assertIn("[Old Decision](2026-12-02-old.md)", index_text)

    def test_drift_detected(self):
        self.assertEqual(ai.generate(self.root), 0)
        (self.root / ADR_DIR / "index.md").write_text("stale\n", encoding="utf-8")
        errs = ai.check(self.root, revision_allowlist={})
        self.assertTrue(any("out of date" in e for e in errs))

    def test_invalid_status_and_domain_rejected(self):
        self.write(f"{ADR_DIR}/2026-12-03-bad.md", make_adr("Bad", "D1 only", "unknown"))
        errs = ai.check(self.root, revision_allowlist={})
        self.assertTrue(any("狀態 must start with" in e for e in errs))
        self.assertTrue(any("領域 must be one of" in e for e in errs))

    def test_superseded_ref_in_agents_md_rejected_without_prefix_false_positive(self):
        self.write(f"{ADR_DIR}/2026-12-01-consolidated.md", make_adr("Consolidated", "accepted", "architecture"))
        self.write(f"{ADR_DIR}/2026-12-01.md", make_adr("Base", "superseded by consolidated", "architecture"))
        self.assertEqual(ai.generate(self.root), 0)
        self.write("AGENTS.md", f"See `{ADR_DIR}/2026-12-01-consolidated.md` and `{PLAN_DIR}/2026-12-02-old.md`.\n")
        self.assertEqual(ai.check(self.root, revision_allowlist={}), [])

        self.write("AGENTS.md", f"See `{ADR_DIR}/2026-12-02-old.md`.\n")
        errs = ai.check(self.root, revision_allowlist={})
        self.assertTrue(any("2026-12-02-old.md" in e for e in errs))

    def test_revision_limit_and_shrinking_ratchet(self):
        self.write(f"{ADR_DIR}/2026-12-03-revs.md", make_adr("Many Revs", "accepted", "seller", revisions=4))
        self.assertEqual(ai.generate(self.root), 0)
        errs = ai.check(self.root, revision_allowlist={})
        self.assertTrue(any("has 4 `## 修訂` sections" in e for e in errs))

        self.assertEqual(ai.check(self.root, revision_allowlist={"2026-12-03-revs.md": 4}), [])

        errs = ai.check(self.root, revision_allowlist={"2026-12-03-revs.md": 5})
        self.assertTrue(any("lower or remove allowlist entry" in e for e in errs))


if __name__ == "__main__":
    unittest.main()
