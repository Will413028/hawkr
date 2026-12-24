#!/usr/bin/env python3
"""跑 mutation 清單：在工作樹裡把檔案的 old 換成 new，執行指定測試，測試要變紅。

清單格式與用法見 mutation/README.md。只用標準函式庫。
"""
from __future__ import annotations

import argparse
import base64
import contextlib
import hashlib
import json
import os
import re
import shlex
import signal
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
TIMEOUT_SECONDS = 15 * 60
COMPILE_WORKERS = 4
FRAMEWORK_TIMEOUT_SECONDS = TIMEOUT_SECONDS + 5 * 60
REQUIRED = ("id", "stack", "file", "old", "new", "test", "why")
TS_PACKAGE_PREFIX = "ts-package:"
SWIFT_PACKAGE_PREFIX = "swift-package:"
FIXED_STACKS = ("go-integration", "go", "website", "admin", "ts-package:hawkr-api-ts", "swift-package:HawkrKit")
GO_MODULE_PREFIXES = ("go-integration:", "go:")

KILLED = "KILLED"
PASS = "PASS"
SKIPPED = "SKIPPED"
SURVIVED = "SURVIVED"
TIMEOUT = "TIMEOUT"
APPLY_FAILED = "APPLY-FAILED"
BUILD_FAILED = "BUILD-FAILED"
BUILD_ERROR = "BUILD-ERROR"
ERROR = "ERROR"
NO_TESTS = "NO_TESTS"


class ManifestError(Exception):
    pass


@dataclass(frozen=True)
class Mutant:
    id: str
    stack: str
    file: str
    old: str
    new: str
    test: str
    why: str
    source: str


@dataclass(frozen=True)
class Command:
    argv: list[str]
    cwd: Path
    env: dict[str, str]
    stack: str = ""


def go_stack(stack: str) -> tuple[bool, str] | None:
    """Go 的 stack 解成 (是否 integration, 模組目錄，相對 repo 根目錄)。
    `go`／`go-integration` 是 backend 單體；`go:<dir>`／`go-integration:<dir>` 是 <dir> 這個獨立模組。"""
    if stack in ("go", "go-integration"):
        return stack == "go-integration", "backend"
    for prefix in GO_MODULE_PREFIXES:
        if stack.startswith(prefix):
            return prefix == "go-integration:", stack[len(prefix):]
    return None


def valid_module_dir(d: str) -> bool:
    parts = d.split("/")
    return d != "" and not d.startswith("/") and all(x not in ("", ".", "..") for x in parts)


def valid_stack(stack: str) -> bool:
    if stack in FIXED_STACKS:
        return True
    g = go_stack(stack)
    return g is not None and valid_module_dir(g[1])


def package_dir(stack: str, repo: Path) -> Path:
    """`ts-package:<名>` 是 packages/<名> 這個共用套件。"""
    return repo / "packages" / stack.split(":", 1)[1]


def swift_package_dir(stack: str, repo: Path) -> Path:
    return repo / "ios" / stack.split(":", 1)[1]


def swift_argv(stack: str, *action: str) -> list[str]:
    package = stack.split(":", 1)[1]
    return ["swift", *action, "--package-path", package, "--scratch-path", ".build/kit", "--force-resolved-versions"]


def inside(repo: Path, path: Path) -> bool:
    return path.resolve().is_relative_to(repo.resolve())


WEBSITE_BUILD_ERROR = re.compile(r"Transform failed|SyntaxError|Failed to parse source")
ADMIN_BUILD_ERROR = re.compile(r"TransformError|Transform failed|SyntaxError")
SWIFT_BUILD_ERROR = re.compile(r"(?m)^error: (?:Build failed|fatalError)\s*$|\.swift:\d+:\d+: (?:\x1b\[[0-9;]*m)*error:")
SWIFT_SUMMARY = re.compile(r"(?m)^\S+ Test run with (\d+) tests?(?: in \d+ suites?)? (passed|failed) after")
SWIFT_SKIPPED_TEST = re.compile(r"(?m)^\S+ Test .+ skipped(?:: |\.?\s*$)")
SWIFT_FAILED_TEST = re.compile(r"(?m)^\S+ Test (?!run with ).+ failed after")


def has_build_error(stack: str, output: str) -> bool:
    """測試指令失敗時，輸出是否帶有 mutant 本身壞掉的明確標記（轉換、語法或編譯錯誤）。
    沒有標記的失敗（含沒有測試摘要）一律當作測試擋下。"""
    if stack == "website" or stack.startswith(TS_PACKAGE_PREFIX):
        return WEBSITE_BUILD_ERROR.search(output) is not None
    if stack == "admin":
        return ADMIN_BUILD_ERROR.search(output) is not None
    if stack.startswith(SWIFT_PACKAGE_PREFIX):
        return SWIFT_BUILD_ERROR.search(output) is not None
    return False


def load_manifest(path: Path) -> list[Mutant]:
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as e:
        raise ManifestError(f"{path}: 讀不到或不是 JSON：{e}") from e
    items = data.get("mutants") if isinstance(data, dict) else None
    if not isinstance(items, list) or not items:
        raise ManifestError(f'{path}: 頂層必須是 {{"mutants": [...]}} 且不得為空')
    out: list[Mutant] = []
    seen: set[str] = set()
    for i, raw in enumerate(items):
        where = f"{path}: mutants[{i}]"
        if not isinstance(raw, dict):
            raise ManifestError(f"{where} 必須是物件")
        missing = [k for k in REQUIRED if k not in raw]
        if missing:
            raise ManifestError(f"{where} 缺欄位：{', '.join(missing)}")
        extra = [k for k in raw if k not in REQUIRED]
        if extra:
            raise ManifestError(f"{where} 有未知欄位：{', '.join(extra)}")
        for k in REQUIRED:
            if not isinstance(raw[k], str):
                raise ManifestError(f"{where}.{k} 必須是字串")
        for k in ("id", "file", "old", "test", "why"):
            if raw[k] == "":
                raise ManifestError(f"{where}.{k} 不得為空")
        if raw["old"] == raw["new"]:
            raise ManifestError(f"{where} old 與 new 相同")
        if not valid_stack(raw["stack"]):
            raise ManifestError(f"{where} 未知的 stack：{raw['stack']}")
        if raw["id"] in seen:
            raise ManifestError(f"{where} id 重複：{raw['id']}")
        seen.add(raw["id"])
        out.append(Mutant(source=str(path), **raw))
    return out


def split_selector(selector: str) -> tuple[str, str]:
    parts = selector.strip().split(None, 1)
    if not parts:
        raise ManifestError("test 選擇器不得為空")
    return parts[0], (parts[1] if len(parts) > 1 else "")


UNSAFE_SPECIFIER = re.compile(r"[*?\[\]{}~$`()<>|&;\\\s]")
WEBSITE_SHAPES = (["vitest", "run", "--project", "unit"], ["vitest", "run", "--project=unit"])
EXPECTED_SHAPE = {
    "admin": "node [--import <specifier>]... --test（specifier 不得以 - 開頭，不得含 glob、shell 字元或空白）",
    "website": "vitest run --project unit（或 --project=unit），前後不得有其他 token",
}


def matches_script_grammar(app: str, argv: list[str]) -> bool:
    """runner 要在 script 後面接自己的參數且不經 shell，所以 script 必須完全符合文法，不是只檢查幾個性質。"""
    if app == "website":
        return argv in WEBSITE_SHAPES
    if not argv or argv[0] != "node" or argv[-1:] != ["--test"]:
        return False
    middle = argv[1:-1]
    if len(middle) % 2:
        return False
    for flag, spec in zip(middle[::2], middle[1::2]):
        if flag != "--import" or not spec or spec.startswith("-") or UNSAFE_SPECIFIER.search(spec):
            return False
    return True


def package_script(repo: Path, app: str, name: str) -> list[str]:
    """`<app>/package.json` 的 script 拆成 argv；測試的載入方式只在那裡寫一次。"""
    path = repo / app / "package.json"
    try:
        script = json.loads(path.read_text(encoding="utf-8"))["scripts"][name]
    except (OSError, ValueError, KeyError, TypeError) as e:
        raise ManifestError(f"{path} 讀不到 script {name!r}：{e}") from e
    where = f"{path} 的 script {name!r}"
    if not isinstance(script, str):
        raise ManifestError(f"{where} 必須是字串")
    try:
        argv = shlex.split(script)
    except ValueError as e:
        raise ManifestError(f"{where} 無法拆成 argv：{e}") from e
    if not matches_script_grammar(app, argv):
        raise ManifestError(f"{where} 不符合預期形狀 {EXPECTED_SHAPE[app]}：{script}")
    return argv


def build_command(stack: str, selector: str, repo: Path = REPO) -> Command:
    head, rest = split_selector(selector)
    env = dict(os.environ)
    g = go_stack(stack)
    if g is not None:
        integration, moddir = g
        if not rest:
            raise ManifestError("go 選擇器必須是「<套件> <regex>」")
        argv = ["go", "test", "-json", "-count=1", "-vet=off", "-timeout", f"{FRAMEWORK_TIMEOUT_SECONDS}s"]
        if integration:
            argv += ["-tags", "integration"]
        argv += [f"./{head.strip('/')}/", "-run", rest]
        env["GOWORK"] = "off"
        return Command(argv, repo / moddir, env, stack)
    if stack == "admin":
        argv = package_script(repo, "admin", "test:file") + ["--test-reporter=tap"]
        if rest:
            argv += ["--test-name-pattern", rest]
        argv.append(head)
        return Command(argv, repo / "admin", env, stack)
    if stack == "website":
        argv = ["pnpm", "exec", *package_script(repo, "website", "test:file"), head, "--reporter=json"]
        if rest:
            argv += [f"-t={rest}"]
        return Command(argv, repo / "website", env, stack)
    if stack.startswith(TS_PACKAGE_PREFIX):
        argv = ["pnpm", "exec", "vitest", "run", head, "--reporter=json"]
        if rest:
            argv += [f"-t={rest}"]
        return Command(argv, package_dir(stack, repo), env, stack)
    if stack.startswith(SWIFT_PACKAGE_PREFIX):
        if not rest:
            raise ManifestError("swift 選擇器必須是「<測試檔> <regex>」")
        return Command([*swift_argv(stack, "test"), "--filter", rest], repo / "ios", env, stack)
    raise ValueError(f"未知的 stack：{stack}")


def build_check_command(stack: str, selector: str, file: str, repo: Path = REPO) -> Command | None:
    """變更後先確認還編譯得過；website 沒有便宜的逐 mutant 編譯，改看測試輸出（ran_no_tests）。"""
    env = dict(os.environ)
    g = go_stack(stack)
    if g is not None:
        integration, moddir = g
        head, _ = split_selector(selector)
        argv = ["go", "test", "-c", "-o", os.devnull]
        if integration:
            argv += ["-tags", "integration"]
        argv.append(f"./{head.strip('/')}/")
        env["GOWORK"] = "off"
        return Command(argv, repo / moddir, env, stack)
    if stack.startswith(SWIFT_PACKAGE_PREFIX):
        return Command(swift_argv(stack, "build", "--build-tests"), repo / "ios", env, stack)
    return None


def test_file(stack: str, selector: str, repo: Path = REPO) -> Path:
    head, _ = split_selector(selector)
    g = go_stack(stack)
    if g is not None:
        return repo / g[1] / head
    if stack == "website":
        return repo / "website" / head
    if stack == "admin":
        return repo / "admin" / head
    if stack.startswith(SWIFT_PACKAGE_PREFIX):
        return swift_package_dir(stack, repo) / head
    return package_dir(stack, repo) / head


SQL_STATEMENT = re.compile(r'(?im)^\s*(?:CREATE|ALTER|DROP)\b.*')
SQL_DEFINITION = re.compile(r'(?i)^\s*CREATE\s+(?:OR\s+REPLACE\s+)?(VIEW|FUNCTION)\s+([\w."]+)')


def superseding_migration(m: Mutant, path: Path) -> str | None:
    if path.suffix != ".sql" or not (path.parent / "atlas.sum").is_file():
        return None
    text = path.read_text(encoding="utf-8")
    end = text.index(m.old) + len(m.old)
    statements = [s for s in SQL_STATEMENT.finditer(text) if s.start() < end]
    found = SQL_DEFINITION.match(statements[-1].group()) if statements else None
    if found is None:
        return None
    kind, name = found.groups()
    again = re.compile(rf'(?im)^\s*(?:CREATE\s+(?:OR\s+REPLACE\s+)?|DROP\s+){kind}\s+(?:IF\s+EXISTS\s+)?{re.escape(name)}(?![\w."])')
    later = [q for q in sorted(path.parent.glob("*.sql")) if q.name > path.name and again.search(q.read_text(encoding="utf-8"))]
    return f"{name} 已由較新的 {later[-1].name} 重新定義，改 {path.name} 沒有作用" if later else None


def check_mutant(m: Mutant, repo: Path = REPO) -> str | None:
    """回傳問題描述；沒問題回 None（只讀，不執行測試）。"""
    path = repo / m.file
    if not inside(repo, path):
        return f"檔案在 repo 之外：{m.file}"
    if not path.is_file():
        return f"檔案不存在：{m.file}"
    count = path.read_text(encoding="utf-8").count(m.old)
    if count != 1:
        return f"old 在 {m.file} 出現 {count} 次（必須剛好 1 次）"
    if (stale := superseding_migration(m, path)) is not None:
        return stale
    g = go_stack(m.stack)
    if g is not None and ":" in m.stack:
        moddir = repo / g[1]
        if not inside(repo, moddir) or not (moddir / "go.mod").is_file():
            return f"Go 模組目錄不存在或沒有 go.mod：{g[1]}"
    if m.stack.startswith(SWIFT_PACKAGE_PREFIX) and not split_selector(m.test)[1]:
        return "swift 選擇器必須是「<測試檔> <regex>」"
    target = test_file(m.stack, m.test, repo)
    if not inside(repo, target):
        return f"測試路徑在 repo 之外：{m.test.split()[0]}"
    if not target.exists():
        return f"測試路徑不存在：{target.relative_to(repo)}"
    return None


def go_test_stack_problem(m: Mutant, repo: Path) -> str | None:
    g = go_stack(m.stack)
    if g is None:
        return None
    package = test_file(m.stack, m.test, repo)
    pattern = split_selector(m.test)[1].split("/")[0]
    try:
        wanted = re.compile(pattern)
    except re.error:
        return f"{m.source}: mutant {m.id}: test selector {pattern!r} is not a valid regex"
    with_integration = g[0]

    def matches_build_constraint(expression: str) -> bool:
        tokens = re.findall(r"&&|\|\||[!()]|[A-Za-z0-9_.]+", expression)
        if "".join(tokens) != re.sub(r"\s+", "", expression):
            raise ValueError("invalid go:build expression")
        position = 0

        def take(token: str) -> bool:
            nonlocal position
            if position < len(tokens) and tokens[position] == token:
                position += 1
                return True
            return False

        def parse_unary() -> bool:
            nonlocal position
            if take("!"):
                return not parse_unary()
            if take("("):
                value = parse_or()
                if not take(")"):
                    raise ValueError("unclosed go:build expression")
                return value
            if position >= len(tokens):
                raise ValueError("missing go:build expression term")
            tag = tokens[position]
            position += 1
            return with_integration if tag == "integration" else True

        def parse_and() -> bool:
            value = parse_unary()
            while take("&&"):
                right = parse_unary()
                value = value and right
            return value

        def parse_or() -> bool:
            value = parse_and()
            while take("||"):
                right = parse_and()
                value = value or right
            return value

        result = parse_or()
        if position != len(tokens):
            raise ValueError("unexpected token in go:build expression")
        return result

    for source in package.glob("*_test.go"):
        content = source.read_text(encoding="utf-8")
        match = re.search(r"(?m)^//go:build\s+([^\r\n]+)", content)
        if match:
            try:
                if not matches_build_constraint(match.group(1)):
                    continue
            except ValueError:
                continue
        for name in re.findall(r"(?m)^func\s+(Test\w+)\s*\(", content):
            if wanted.search(name):
                return None
    return f"{m.source}: mutant {m.id}: no test matching {pattern} compiles under stack {m.stack}; use go-integration if it lives in an integration-tagged file"


def test_counts(stack: str, output: str) -> tuple[int, int] | None:
    if go_stack(stack) is not None:
        passed = failed = 0
        found = False
        for line in output.splitlines():
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                continue
            if event.get("Test") and event.get("Action") in ("pass", "fail"):
                found = True
                passed += event["Action"] == "pass"
                failed += event["Action"] == "fail"
        return (passed, failed) if found else None
    if stack == "admin":
        tests = re.search(r"(?m)^# tests (\d+)\s*$", output)
        passed = re.search(r"(?m)^# pass (\d+)\s*$", output)
        failed = re.search(r"(?m)^# fail (\d+)\s*$", output)
        if tests and passed and failed:
            return int(passed.group(1)), int(failed.group(1))
        return None
    if stack == "website" or stack.startswith(TS_PACKAGE_PREFIX):
        fields = {key: re.search(rf'"{key}"\s*:\s*(\d+)', output)
                  for key in ("numTotalTests", "numPassedTests", "numFailedTests")}
        if all(fields.values()):
            return int(fields["numPassedTests"].group(1)), int(fields["numFailedTests"].group(1))
        return None
    if stack.startswith(SWIFT_PACKAGE_PREFIX):
        summary = SWIFT_SUMMARY.search(output)
        if summary is None:
            return None
        total = int(summary.group(1))
        failed = len(SWIFT_FAILED_TEST.findall(output))
        if summary.group(2) == "failed":
            failed = max(failed, 1)
        skipped = len(SWIFT_SKIPPED_TEST.findall(output))
        return max(total - failed - skipped, 0), failed
    return None


def is_test_command(cmd: Command) -> bool:
    return "-json" in cmd.argv or "--reporter=json" in cmd.argv or "--test" in cmd.argv or cmd.argv[:2] == ["swift", "test"]


def vitest_report_path(cmd: Command) -> Path | None:
    if cmd.stack == "website" or cmd.stack.startswith(TS_PACKAGE_PREFIX):
        return cmd.cwd / ".vitest" / "json" / "output.json"
    return None


def run_test(cmd: Command) -> str:
    report_path = vitest_report_path(cmd) if is_test_command(cmd) else None
    if report_path is not None:
        with contextlib.suppress(FileNotFoundError):
            report_path.unlink()
    try:
        proc = subprocess.Popen(
            cmd.argv, cwd=cmd.cwd, env=cmd.env, start_new_session=True,
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
        )
    except OSError as e:
        print(f"    無法執行 {cmd.argv[0]}：{e}", file=sys.stderr)
        return ERROR
    try:
        out, _ = proc.communicate(timeout=TIMEOUT_SECONDS)
    except subprocess.TimeoutExpired:
        with contextlib.suppress(ProcessLookupError):
            os.killpg(proc.pid, signal.SIGKILL)
        proc.communicate()
        return TIMEOUT
    count_output = out
    if report_path is not None:
        try:
            count_output = report_path.read_text(encoding="utf-8")
        except OSError:
            pass
        with contextlib.suppress(FileNotFoundError):
            report_path.unlink()
    counts = test_counts(cmd.stack, count_output) if is_test_command(cmd) else None
    if is_test_command(cmd) and counts is not None and counts[0] + counts[1] == 0:
        return NO_TESTS
    if proc.returncode == 0:
        if is_test_command(cmd):
            if counts is None:
                return NO_TESTS
            return "PASS" if counts[1] == 0 and counts[0] > 0 else "FAIL"
        return "PASS"
    sys.stdout.write("".join("    | " + ln + "\n" for ln in out.splitlines()[-25:]))
    if has_build_error(cmd.stack, out):
        return BUILD_ERROR
    if cmd.stack.startswith(SWIFT_PACKAGE_PREFIX) and is_test_command(cmd) and counts is None:
        return NO_TESTS
    return "FAIL"


def atlas_sum(directory: Path) -> str:
    """Atlas 的 atlas.sum 內容：逐檔累加的 SHA-256，第一行是「檔名＋逐檔雜湊」的總雜湊。"""
    names = sorted(p.name for p in directory.iterdir() if p.is_file() and p.suffix == ".sql")
    running = hashlib.sha256()
    hashes = []
    for name in names:
        body = (directory / name).read_bytes()
        running.update(name.encode("utf-8"))
        running.update(body)
        hashes.append(base64.b64encode(running.copy().digest()).decode("ascii"))
    total = hashlib.sha256()
    for name, h in zip(names, hashes):
        total.update(name.encode("utf-8"))
        total.update(h.encode("ascii"))
    lines = [f"h1:{base64.b64encode(total.digest()).decode('ascii')}"]
    lines += [f"{name} h1:{h}" for name, h in zip(names, hashes)]
    return "\n".join(lines) + "\n"


@contextlib.contextmanager
def applied_mutant(m: Mutant, repo: Path):
    if not inside(repo, repo / m.file):
        print(f"    檔案在 repo 之外：{m.file}")
        raise ManifestError(APPLY_FAILED)
    path = repo / m.file
    original = path.read_bytes()
    count = original.decode("utf-8").count(m.old)
    if count != 1:
        print(f"    old 出現 {count} 次（必須剛好 1 次）")
        raise ManifestError(APPLY_FAILED)
    mutated = original.decode("utf-8").replace(m.old, m.new, 1).encode("utf-8")
    sum_path = path.parent / "atlas.sum"
    sum_original = sum_path.read_bytes() if path.suffix == ".sql" and sum_path.is_file() else None
    try:
        path.write_bytes(mutated)
        if sum_original is not None:
            sum_path.write_text(atlas_sum(path.parent), encoding="utf-8")
        yield
    finally:
        path.write_bytes(original)
        if sum_original is not None:
            sum_path.write_bytes(sum_original)


def run_mutant(m: Mutant, repo: Path, builder, runner, build_builder=None) -> str:
    if not inside(repo, repo / m.file):
        print(f"    檔案在 repo 之外：{m.file}")
        return APPLY_FAILED
    cmd = builder(m.stack, m.test, repo)
    baseline = runner(cmd)
    if baseline == NO_TESTS:
        return ERROR
    if baseline != "PASS":
        return ERROR
    try:
        with applied_mutant(m, repo):
            build = build_builder(m.stack, m.test, m.file, repo) if build_builder else None
            if build is not None:
                built = runner(build)
                if built in (TIMEOUT, ERROR):
                    return built
                if built != "PASS":
                    return BUILD_FAILED
            outcome = runner(cmd)
    except ManifestError:
        return APPLY_FAILED
    if outcome == TIMEOUT:
        return TIMEOUT
    if outcome == NO_TESTS:
        return ERROR
    if outcome == BUILD_ERROR:
        return BUILD_FAILED
    return KILLED if outcome != "PASS" else SURVIVED


def select(manifests: list[str], stack: str | None) -> list[Mutant]:
    mutants: list[Mutant] = []
    for p in manifests:
        mutants += load_manifest(Path(p))
    if stack is not None:
        mutants = [m for m in mutants if m.stack == stack]
    return mutants


def shard(mutants: list[Mutant], spec: str) -> list[Mutant]:
    k, sep, n = spec.partition("/")
    if not (sep and k.isdigit() and n.isdigit() and 1 <= int(k) <= int(n)):
        raise ManifestError(f"--shard 要寫成 k/n 且 1 <= k <= n：{spec}")
    return mutants[int(k) - 1::int(n)]


def summarize(results: list[tuple[Mutant, str]], compile_mode: bool = False) -> str:
    lines = ["| 結果 | id | 檔案 | 測試 |", "|---|---|---|---|"]
    for m, r in results:
        lines.append(f"| {r} | {m.id} | `{m.file}` | `{m.test}` |")
    lines.append("")
    if compile_mode:
        passed = sum(1 for _, r in results if r == PASS)
        skipped = sum(1 for _, r in results if r == SKIPPED)
        suffix = f"，略過 {skipped}" if skipped else ""
        lines.append(f"{passed}/{len(results)} 編譯通過{suffix}")
    else:
        killed = sum(1 for _, r in results if r == KILLED)
        lines.append(f"{killed}/{len(results)} KILLED")
    return "\n".join(lines)


def execute(mutants: list[Mutant], repo: Path = REPO, builder=build_command, runner=run_test,
            build_builder=build_check_command) -> int:
    results: list[tuple[Mutant, str]] = []
    for m in mutants:
        print(f"== {m.id} [{m.stack}] {m.file}", flush=True)
        result = run_mutant(m, repo, builder, runner, build_builder)
        print(f"{result}: {m.id}  ({m.why})", flush=True)
        results.append((m, result))
    summary = summarize(results)
    print("\n" + summary)
    out = os.environ.get("GITHUB_STEP_SUMMARY")
    if out:
        with open(out, "a", encoding="utf-8") as f:
            f.write(summary + "\n")
    return 0 if results and all(r == KILLED for _, r in results) else 1


def execute_baseline(mutants: list[Mutant], repo: Path = REPO, builder=build_command, runner=run_test) -> int:
    results: list[tuple[Mutant, str]] = []
    for m in mutants:
        print(f"== {m.id} [{m.stack}] {m.file}", flush=True)
        problem = check_mutant(m, repo)
        if problem is None:
            problem = go_test_stack_problem(m, repo)
        if problem is None and m.stack in EXPECTED_SHAPE:
            try:
                builder(m.stack, m.test, repo)
            except ManifestError as e:
                problem = str(e)
        if problem:
            print(f"ERROR: {m.id}  {problem}", flush=True)
            results.append((m, ERROR))
            continue
        outcome = runner(builder(m.stack, m.test, repo))
        result = PASS if outcome == PASS else ERROR
        print(f"{result}: {m.id}" + (f"  baseline status={outcome}" if result == ERROR else ""), flush=True)
        results.append((m, result))
    counts: dict[str, dict[str, int]] = {}
    for m, result in results:
        counts.setdefault(m.stack, {PASS: 0, ERROR: 0})[result] += 1
    print("\nBaseline counts per stack:")
    for stack, values in sorted(counts.items()):
        print(f"{stack}: PASS={values[PASS]} ERROR={values[ERROR]}")
    errors = [(m, r) for m, r in results if r == ERROR]
    print(f"Baseline: {len(results) - len(errors)}/{len(results)} PASS; {len(errors)} ERROR")
    for m, _ in errors:
        print(f"ERROR: {m.source} :: {m.id} [{m.stack}] {m.test}")
    return 1 if errors or not results else 0


def vet_command(m: Mutant, repo: Path, overlay: Path | None = None) -> Command:
    integration, moddir = go_stack(m.stack)
    argv = ["go", "vet", "-atomic"]
    if overlay is not None:
        argv += ["-overlay", str(overlay)]
    if integration:
        argv += ["-tags", "integration"]
    head, _ = split_selector(m.test)
    argv.append(f"./{head.strip('/')}/")
    return Command(argv, repo / moddir, {**os.environ, "GOWORK": "off"}, m.stack)


def compile_mutant(m: Mutant, repo: Path, runner, tmp: Path) -> str:
    if go_stack(m.stack) is None or not m.file.endswith(".go"):
        return SKIPPED
    path = (repo / m.file).resolve()
    text = path.read_text(encoding="utf-8")
    if text.count(m.old) != 1:
        return APPLY_FAILED
    replacement = tmp / path.name
    replacement.write_text(text.replace(m.old, m.new, 1), encoding="utf-8")
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(path): str(replacement)}}), encoding="utf-8")
    outcome = runner(vet_command(m, repo, overlay))
    if outcome in (PASS, TIMEOUT, ERROR):
        return outcome
    return BUILD_FAILED


def separate_broken_packages(results: list[tuple[Mutant, str]], repo: Path, runner) -> list[tuple[Mutant, str]]:
    """套件本來就編譯不過（缺系統函式庫、程式寫到一半）時改報 ERROR，不算 mutant 壞掉。"""
    healthy: dict[tuple[str, ...], bool] = {}
    out = []
    for m, result in results:
        if result == BUILD_FAILED:
            cmd = vet_command(m, repo)
            key = (str(cmd.cwd), *cmd.argv)
            if key not in healthy:
                healthy[key] = runner(cmd) == PASS
                if not healthy[key]:
                    print(f"    {cmd.argv[-1]} 沒套用 mutant 也編譯不過，先修環境或程式")
            if not healthy[key]:
                result = ERROR
        out.append((m, result))
    return out


def execute_compile(mutants: list[Mutant], repo: Path = REPO, runner=run_test) -> int:
    """逐個 mutant 用 go 的 -overlay 疊上改過的檔做型別檢查；工作樹不動，所以能平行跑。
    overlay 的鍵要是解開 symlink 的路徑，否則 go 不會套用、壞的 mutant 會通過。"""
    repo = repo.resolve()
    with tempfile.TemporaryDirectory(prefix="mutation-compile-") as tmp:
        def one(item: tuple[int, Mutant]) -> str:
            i, m = item
            own = Path(tmp) / f"{i}-{re.sub(r'[^A-Za-z0-9_.-]', '_', m.id)[:80]}"
            own.mkdir()
            return compile_mutant(m, repo, runner, own)

        with ThreadPoolExecutor(COMPILE_WORKERS) as pool:
            results = list(zip(mutants, pool.map(one, enumerate(mutants))))
        results = separate_broken_packages(results, repo, runner)
    for m, result in results:
        print(f"{result}: {m.id}  ({m.why})", flush=True)
    summary = summarize(results, compile_mode=True)
    print("\n" + summary)
    out = os.environ.get("GITHUB_STEP_SUMMARY")
    if out:
        with open(out, "a", encoding="utf-8") as f:
            f.write(summary + "\n")
    return 1 if any(r not in (PASS, SKIPPED) for _, r in results) else 0


def changed_since(mutants: list[Mutant], ref: str, repo: Path = REPO) -> list[Mutant]:
    """只留 ref 之後新增或改過的 mutant（以清單檔為單位比對；ref 裡沒有的清單整份算新的）。"""
    def git(*args: str) -> subprocess.CompletedProcess:
        return subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True, encoding="utf-8")

    if git("rev-parse", "--verify", "--quiet", f"{ref}^{{commit}}").returncode != 0:
        raise ManifestError(f"--changed-since 的 commit 不存在：{ref}")
    before: dict[str, list[dict]] = {}
    for source in {m.source for m in mutants}:
        rel = Path(source).resolve().relative_to(repo.resolve()).as_posix()
        shown = git("show", f"{ref}:{rel}")
        try:
            items = json.loads(shown.stdout)["mutants"] if shown.returncode == 0 else []
        except (json.JSONDecodeError, KeyError, TypeError):
            items = []
        before[source] = items if isinstance(items, list) else []
    return [m for m in mutants if {k: getattr(m, k) for k in REQUIRED} not in before[m.source]]


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("manifests", nargs="+")
    ap.add_argument("--stack")
    ap.add_argument("--stack-counts", action="store_true", help="印出每個 stack 的 mutant 數（JSON 物件）")
    ap.add_argument("--shard", help="只跑第 k 份（k/n，依清單順序輪流分配）")
    ap.add_argument("--validate", action="store_true", help="只檢查格式、old 恰好一次與測試路徑，不執行")
    ap.add_argument("--compile", action="store_true", help="只檢查 Go mutant 編譯得過（不改工作樹、不跑測試）")
    ap.add_argument("--changed-since", metavar="REF", help="只處理清單裡在 REF 之後新增或改過的 mutant")
    ap.add_argument("--baseline", action="store_true", help="只驗證每個 selector 在未變異程式碼上有測試成功，不套用 mutant")
    args = ap.parse_args(argv)
    try:
        if args.stack_counts:
            counts: dict[str, int] = {}
            for m in select(args.manifests, None):
                counts[m.stack] = counts.get(m.stack, 0) + 1
            print(json.dumps(counts, sort_keys=True))
            return 0
        mutants = select(args.manifests, args.stack)
        if args.changed_since:
            mutants = changed_since(mutants, args.changed_since)
            if not mutants:
                print(f"{args.changed_since} 之後沒有新增或改過的 mutant")
                return 0
        if args.shard:
            mutants = shard(mutants, args.shard)
        if args.validate:
            bad = 0
            for m in mutants:
                problem = check_mutant(m, REPO)
                if problem is None:
                    problem = go_test_stack_problem(m, REPO)
                if problem is None and m.stack in EXPECTED_SHAPE:
                    try:
                        build_command(m.stack, m.test, REPO)
                    except ManifestError as e:
                        problem = str(e)
                print(f"{'FAIL' if problem else 'ok'}: {m.id}" + (f"  {problem}" if problem else ""))
                bad += bool(problem)
            return 1 if bad else 0
        if not mutants:
            print("沒有符合的 mutant", file=sys.stderr)
            return 1
        if args.compile:
            bad = 0
            for m in mutants:
                problem = check_mutant(m, REPO)
                if problem is not None:
                    print(f"FAIL: {m.id}  {problem}")
                    bad += 1
                if m.stack in EXPECTED_SHAPE:
                    try:
                        build_command(m.stack, m.test, REPO)
                    except ManifestError as e:
                        print(f"FAIL: {m.id}  {e}")
                        bad += 1
            if bad:
                return 1
            return execute_compile(mutants)
        if args.baseline:
            return execute_baseline(mutants)
        return execute(mutants)
    except ManifestError as e:
        print(f"清單錯誤：{e}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
