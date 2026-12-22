import contextlib
import importlib.util
import io
import json
import tempfile
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("check_ui_text", Path(__file__).with_name("check_ui_text.py"))
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)

SOURCE = "Text(.homeTitle)\n"
CATALOG = "Hawkr/Localizable.xcstrings"


def unit(state="translated", value="首頁"):
    return {"stringUnit": {"state": state, "value": value}}


def catalog(localizations):
    return json.dumps({"sourceLanguage": "zh-Hant", "strings": {"home.title": {"extractionState": "manual", "localizations": localizations}}})


class CheckTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.ios = Path(tmp.name)
        self.write("Hawkr/View.swift", SOURCE)
        self.write("HawkrKit/Sources/HawkrKit/Model.swift", SOURCE)
        self.write(CATALOG, catalog({"zh-Hant": unit()}))

    def write(self, name, text):
        path = self.ios / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def assert_fails(self, fragment):
        found = mod.check(self.ios)
        self.assertEqual(len(found), 1, found)
        self.assertIn(fragment, found[0])
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(mod.main(self.ios), 1)

    def test_clean(self):
        self.assertEqual(mod.check(self.ios), [])

    def test_hardcoded_text(self):
        for name, src, line in (
            ("plain", 'let a = "首頁"\n', 1),
            ("multiline", 'let a = """\n  home\n  首頁\n  """\n', 3),
            ("raw", 'let a = #"ホーム"#\n', 1),
            ("inside interpolation", 'let a = "x \\(f("首頁"))"\n', 1),
            ("fullwidth punctuation", 'let a = "home："\n', 1),
            ("unicode escape", 'let a = "\\u{9996}"\n', 1),
        ):
            with self.subTest(name):
                self.write("Hawkr/View.swift", src)
                self.assert_fails(f"Hawkr/View.swift:{line}:")

    def test_hardcoded_text_in_the_package(self):
        self.write("HawkrKit/Sources/HawkrKit/Model.swift", 'let a = "首頁"\n')
        self.assert_fails("HawkrKit/Sources/HawkrKit/Model.swift:1:")

    def test_text_outside_strings_and_outside_the_scan_is_ignored(self):
        self.write("Hawkr/View.swift", '// 首頁\nlet a = "home"\n')
        self.write("HawkrKit/Sources/HawkrAPI/gen/a.pb.swift", 'let a = "首頁"\n')
        self.write("HawkrKit/Tests/ATests.swift", 'let a = "首頁"\n')
        self.write("HawkrUITests/AUITests.swift", 'let a = "首頁"\n')
        self.assertEqual(mod.check(self.ios), [])

    def test_generated_marker_does_not_exempt_a_file(self):
        self.write("Hawkr/View.swift", 'let m = "@generated"\nlet a = "首頁"\n')
        self.assert_fails("Hawkr/View.swift:2:")

    def test_key_written_as_a_string(self):
        self.write("Hawkr/View.swift", 'Text("home.title")\n')
        self.assert_fails("Hawkr/View.swift:1:")

    def test_key_without_a_generated_symbol(self):
        entry = {"localizations": {"zh-Hant": unit()}, "extractionState": "stale"}
        self.write(CATALOG, json.dumps({"strings": {"home.title": entry}}))
        self.assert_fails("extractionState")

    def test_empty_catalog(self):
        self.write(CATALOG, json.dumps({"strings": {}}))
        self.assert_fails("沒有任何 key")

    def test_translations(self):
        for name, localizations, fragment in (
            ("missing", {}, "缺少"),
            ("other language only", {"en": unit()}, "缺少"),
            ("needs review", {"zh-Hant": unit(state="needs_review")}, "translated"),
            ("empty value", {"zh-Hant": unit(value=" ")}, "空"),
            ("one bad plural", {"zh-Hant": {"variations": {"plural": {"one": unit(), "other": unit(state="new")}}}}, "translated"),
        ):
            with self.subTest(name):
                self.write(CATALOG, catalog(localizations))
                self.assert_fails(f"home.title: {'缺少' if fragment == '缺少' else 'zh-Hant'}")
                self.assertIn(fragment, mod.check(self.ios)[0])

    def test_nothing_scanned_fails(self):
        for name, fragment in (
            ("Hawkr/View.swift", "Hawkr: 沒有掃到"),
            ("HawkrKit/Sources/HawkrKit/Model.swift", "HawkrKit/Sources: 沒有掃到"),
            (CATALOG, "xcstrings"),
        ):
            with self.subTest(name):
                path = self.ios / name
                text = path.read_text(encoding="utf-8")
                path.unlink()
                self.assert_fails(fragment)
                self.write(name, text)


if __name__ == "__main__":
    unittest.main()
