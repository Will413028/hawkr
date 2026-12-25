import contextlib
import io
import json
import os
import shlex
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import run  # noqa: E402

CHECK = "import sys;sys.exit(1 if 'MUTATED' in open(sys.argv[1]).read() else 0)"


class Base(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.repo = Path(self._tmp.name)
        env = mock.patch.dict(os.environ)
        env.start()
        self.addCleanup(env.stop)
        os.environ.pop("GITHUB_STEP_SUMMARY", None)
        quiet = contextlib.ExitStack()
        quiet.enter_context(contextlib.redirect_stdout(io.StringIO()))
        quiet.enter_context(contextlib.redirect_stderr(io.StringIO()))
        self.addCleanup(quiet.close)
        (self.repo / "src.txt").write_text("alpha beta\n", encoding="utf-8")

    def mutant(self, **kw):
        base = dict(id="m", stack="go", file="src.txt", old="beta", new="MUTATED",
                    test="x", why="w", source="t.json")
        base.update(kw)
        return run.Mutant(**base)

    def builder(self, stack, selector, repo):
        return run.Command([sys.executable, "-c", CHECK, str(repo / "src.txt")], repo, dict(os.environ))

    def go(self, m):
        return run.run_mutant(m, self.repo, self.builder, run.run_test)

    def manifest(self, payload, name="m.json"):
        p = self.repo / name
        p.write_text(json.dumps(payload), encoding="utf-8")
        return p


class RunMutantTest(Base):
    def test_killed(self):
        self.assertEqual(self.go(self.mutant()), run.KILLED)

    def test_survived(self):
        self.assertEqual(self.go(self.mutant(new="gamma")), run.SURVIVED)

    def test_baseline_failed(self):
        (self.repo / "src.txt").write_text("MUTATED beta\n", encoding="utf-8")
        self.assertEqual(self.go(self.mutant()), run.ERROR)

    def test_baseline_no_tests_is_error_before_mutating(self):
        self.assertEqual(run.run_mutant(self.mutant(), self.repo, self.builder, lambda cmd: "NO_TESTS"), run.ERROR)
        self.assertEqual((self.repo / "src.txt").read_text(encoding="utf-8"), "alpha beta\n")

    def test_apply_failed_zero_occurrences(self):
        self.assertEqual(self.go(self.mutant(old="nope")), run.APPLY_FAILED)

    def test_apply_failed_two_occurrences(self):
        (self.repo / "src.txt").write_text("beta beta\n", encoding="utf-8")
        self.assertEqual(self.go(self.mutant()), run.APPLY_FAILED)

    def test_restores_after_kill_and_survive(self):
        self.go(self.mutant())
        self.go(self.mutant(new="gamma"))
        self.assertEqual((self.repo / "src.txt").read_text(encoding="utf-8"), "alpha beta\n")

    def test_restores_when_runner_raises(self):
        calls = []

        def runner(cmd):
            calls.append(1)
            if len(calls) == 2:
                raise RuntimeError("boom")
            return "PASS"

        with self.assertRaises(RuntimeError):
            run.run_mutant(self.mutant(), self.repo, self.builder, runner)
        self.assertEqual((self.repo / "src.txt").read_text(encoding="utf-8"), "alpha beta\n")

    def test_timeout_is_not_killed(self):
        seq = iter(["PASS", run.TIMEOUT])
        r = run.run_mutant(self.mutant(), self.repo, self.builder, lambda c: next(seq))
        self.assertEqual(r, run.TIMEOUT)

    def test_build_failure_is_not_killed(self):
        calls = []

        def runner(cmd):
            calls.append(cmd.argv[0])
            return "FAIL" if cmd.argv[0] == "build" else "PASS"

        bb = lambda stack, sel, file, repo: run.Command(["build"], repo, {})
        self.assertEqual(run.run_mutant(self.mutant(), self.repo, self.builder, runner, bb), run.BUILD_FAILED)
        self.assertEqual((self.repo / "src.txt").read_text(encoding="utf-8"), "alpha beta\n")

    def test_build_ok_then_killed(self):
        bb = lambda stack, sel, file, repo: run.Command([sys.executable, "-c", "pass"], repo, {})
        self.assertEqual(run.run_mutant(self.mutant(), self.repo, self.builder, run.run_test, bb), run.KILLED)

    def test_no_tests_executed_is_build_failed(self):
        seq = iter(["PASS", run.BUILD_ERROR])
        r = run.run_mutant(self.mutant(), self.repo, self.builder, lambda c: next(seq))
        self.assertEqual(r, run.BUILD_FAILED)

    def test_escaping_file_is_apply_failed(self):
        self.assertEqual(self.go(self.mutant(file="../x")), run.APPLY_FAILED)

    def test_runner_error_after_mutation_counts_as_killed_only_if_not_pass(self):
        seq = iter(["PASS", "ERROR"])
        r = run.run_mutant(self.mutant(), self.repo, self.builder, lambda c: next(seq))
        self.assertEqual(r, run.KILLED)


class ExecuteTest(Base):
    def test_exit_codes(self):
        self.assertEqual(run.execute([self.mutant()], self.repo, self.builder, build_builder=None), 0)
        self.assertEqual(run.execute([self.mutant(), self.mutant(id="s", new="gamma")], self.repo, self.builder, build_builder=None), 1)
        self.assertEqual(run.execute([], self.repo, self.builder, build_builder=None), 1)

    def test_step_summary_written(self):
        out = self.repo / "summary.md"
        os.environ["GITHUB_STEP_SUMMARY"] = str(out)
        run.execute([self.mutant()], self.repo, self.builder, build_builder=None)
        self.assertIn("1/1 KILLED", out.read_text(encoding="utf-8"))


class ManifestTest(Base):
    good = dict(id="a", stack="go", file="f", old="o", new="n", test="t", why="w")

    def load(self, payload):
        return run.load_manifest(self.manifest(payload))

    def test_valid(self):
        self.assertEqual(len(self.load({"mutants": [self.good]})), 1)

    def test_errors(self):
        bad = [
            {"mutants": []},
            [],
            {"mutants": [dict(self.good, stack="rust")]},
            {"mutants": [{k: v for k, v in self.good.items() if k != "why"}]},
            {"mutants": [dict(self.good, extra="x")]},
            {"mutants": [dict(self.good, old="same", new="same")]},
            {"mutants": [dict(self.good, old="")]},
            {"mutants": [self.good, self.good]},
            {"mutants": [dict(self.good, old=1)]},
        ]
        for payload in bad:
            with self.subTest(payload=payload), self.assertRaises(run.ManifestError):
                self.load(payload)

    def test_new_stacks_valid(self):
        for st in ("admin", "go:backend/gateway", "go-integration:backend/gateway"):
            with self.subTest(stack=st):
                self.assertEqual(self.load({"mutants": [dict(self.good, stack=st)]})[0].stack, st)
        for st in ("go:", "go:/abs", "go:../x", "go:a//b", "go:a/./b", "go:a/", "admin:x", "gox:a"):
            with self.subTest(stack=st), self.assertRaises(run.ManifestError):
                self.load({"mutants": [dict(self.good, stack=st)]})

    def test_validate_module_dir(self):
        mod = self.repo / "svc" / "inv"
        (mod / "internal").mkdir(parents=True)
        (self.repo / "svc" / "nomod").mkdir()
        m = self.mutant(stack="go:svc/inv", test="internal ^T$")
        self.assertIn("go.mod", run.check_mutant(m, self.repo))
        (mod / "go.mod").write_text("module x\n", encoding="utf-8")
        self.assertIsNone(run.check_mutant(m, self.repo))
        self.assertIn("go.mod", run.check_mutant(self.mutant(stack="go:svc/nomod", test="internal ^T$"), self.repo))
        self.assertIn("go.mod", run.check_mutant(self.mutant(stack="go:svc/missing", test="internal ^T$"), self.repo))
        self.assertIn("測試路徑不存在", run.check_mutant(self.mutant(stack="go:svc/inv", test="nope ^T$"), self.repo))

    def test_validate_rejects_escaping_paths(self):
        with tempfile.TemporaryDirectory() as other:
            real = Path(other) / "outside.txt"
            real.write_text("alpha beta\n", encoding="utf-8")
            (self.repo / "link.txt").symlink_to(real)
            for f in ("link.txt", str(real)):
                with self.subTest(file=f):
                    self.assertIn("repo 之外", run.check_mutant(self.mutant(file=f), self.repo))
        (self.repo / "backend").mkdir()
        self.assertIn("repo 之外", run.check_mutant(self.mutant(test="../../x ^T$"), self.repo))

    def test_validate_rejects_a_definition_a_later_migration_replaced(self):
        d = self.repo / "migrations"
        d.mkdir()
        (d / "atlas.sum").write_text("", encoding="utf-8")
        (d / "1.sql").write_text("CREATE VIEW a.v AS\nSELECT 1 AS one;\nCREATE VIEW a.w AS\nSELECT 2 AS two;\nCREATE INDEX i ON a.t (three);\n", encoding="utf-8")
        (d / "2.sql").write_text("CREATE OR REPLACE VIEW a.v AS\nSELECT 3 AS one;\nDROP VIEW a.w_old;\n", encoding="utf-8")
        (self.repo / "backend" / "x").mkdir(parents=True)
        def problem(file, old):
            return run.check_mutant(self.mutant(stack="go", file=f"migrations/{file}", old=old, test="x ^T$"), self.repo)
        self.assertIn("2.sql", problem("1.sql", "1 AS one"))
        self.assertIsNone(problem("1.sql", "2 AS two"))
        self.assertIsNone(problem("1.sql", "three"))
        self.assertIsNone(problem("2.sql", "3 AS one"))

    def test_not_json(self):
        p = self.repo / "x.json"
        p.write_text("{", encoding="utf-8")
        with self.assertRaises(run.ManifestError):
            run.load_manifest(p)

    def test_stack_filter_and_list(self):
        p = self.manifest({"mutants": [self.good, dict(self.good, id="b", stack="website")]})
        self.assertEqual([m.id for m in run.select([str(p)], "website")], ["b"])
        self.assertEqual(len(run.select([str(p)], None)), 2)

    def test_shards_partition_the_selection(self):
        ids = [f"m{i}" for i in range(7)]
        p = self.manifest({"mutants": [dict(self.good, id=i) for i in ids]})
        shards = [[m.id for m in run.shard(run.select([str(p)], None), f"{k}/3")] for k in (1, 2, 3)]
        self.assertEqual(sorted(sum(shards, [])), sorted(ids))
        self.assertEqual([len(s) for s in shards], [3, 2, 2])

    def test_bad_shard_is_a_manifest_error(self):
        for spec in ("0/3", "4/3", "1/0", "x", "1/"):
            with self.subTest(spec=spec), self.assertRaises(run.ManifestError):
                run.shard([], spec)

    def test_stack_counts(self):
        p = self.manifest({"mutants": [self.good, dict(self.good, id="b"), dict(self.good, id="c", stack="website")]})
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(run.main([str(p), "--stack-counts"]), 0)
        self.assertEqual(json.loads(out.getvalue()), {self.good["stack"]: 2, "website": 1})

    def test_main_exit_codes(self):
        p = self.manifest({"mutants": [self.good]})
        self.assertEqual(run.main([str(p), "--stack-counts"]), 0)
        self.assertEqual(run.main([str(p), "--stack", "website"]), 1)
        bad = self.manifest({"mutants": []}, "bad.json")
        self.assertEqual(run.main([str(bad)]), 2)


class CommandTest(unittest.TestCase):
    def test_commands(self):
        repo = Path("/r")
        c = run.build_command("go-integration", "internal/x ^TestA$", repo)
        t = f"{run.FRAMEWORK_TIMEOUT_SECONDS}s"
        self.assertGreater(run.FRAMEWORK_TIMEOUT_SECONDS, run.TIMEOUT_SECONDS)
        self.assertEqual(c.argv, ["go", "test", "-json", "-count=1", "-vet=off", "-timeout", t, "-tags", "integration", "./internal/x/", "-run", "^TestA$"])
        self.assertEqual((c.cwd, c.env["GOWORK"]), (repo / "backend", "off"))
        self.assertNotIn("integration", run.build_command("go", "p ^T$", repo).argv)
        w = run.build_command("website", "a/b.test.ts some name", run.REPO)
        self.assertEqual(w.argv[-2:], ["--reporter=json", "-t=some name"])
        self.assertEqual(run.build_command("website", "a.ts", run.REPO).argv[-2:], ["a.ts", "--reporter=json"])
        self.assertIn("-vet=off", c.argv)

    def test_package_stack_commands(self):
        repo = Path("/r")
        g = run.build_command("go:backend/gateway", "internal/router ^TestA$", repo)
        self.assertEqual((g.cwd, g.env["GOWORK"]), (repo / "backend" / "gateway", "off"))
        self.assertEqual(g.argv[-3:], ["./internal/router/", "-run", "^TestA$"])
        self.assertEqual(run.test_file("go:backend/gateway", "internal/router ^T$", repo), repo / "backend/gateway/internal/router")
        gc = run.build_check_command("go:backend/gateway", "internal/router ^T$", "backend/gateway/internal/router/a.go", repo)
        self.assertEqual(gc.cwd, repo / "backend" / "gateway")
        t = run.build_command("ts-package:hawkr-api-ts", "tests/u.test.ts one two", repo)
        self.assertEqual(t.cwd, repo / "packages" / "hawkr-api-ts")
        self.assertEqual(t.argv[-3:], ["tests/u.test.ts", "--reporter=json", "-t=one two"])
        self.assertEqual(run.test_file("ts-package:hawkr-api-ts", "tests/u.test.ts", repo), repo / "packages/hawkr-api-ts/tests/u.test.ts")
        self.assertTrue(run.has_build_error("ts-package:hawkr-api-ts", "Transform failed with 1 error"))
        self.assertTrue(run.valid_stack("ts-package:hawkr-api-ts"))

    def test_build_check_commands(self):
        repo = Path("/r")
        g = run.build_check_command("go-integration", "internal/x ^T$", "backend/internal/x/a.go", repo)
        self.assertEqual(g.argv, ["go", "test", "-c", "-o", os.devnull, "-tags", "integration", "./internal/x/"])
        self.assertEqual((g.cwd, g.env["GOWORK"]), (repo / "backend", "off"))
        self.assertNotIn("integration", run.build_check_command("go", "p ^T$", "f", repo).argv)
        self.assertIsNone(run.build_check_command("website", "a.ts", "website/a.ts", repo))

    def test_module_go_commands(self):
        repo = Path("/r")
        mod = "backend/gateway"
        c = run.build_command(f"go:{mod}", "internal/usecase ^TestA$", repo)
        self.assertEqual(c.cwd, repo / mod)
        self.assertEqual(c.env["GOWORK"], "off")
        self.assertNotIn("integration", c.argv)
        self.assertEqual(c.argv[-3:], ["./internal/usecase/", "-run", "^TestA$"])
        i = run.build_command(f"go-integration:{mod}", "internal/usecase ^TestA$", repo)
        self.assertEqual(i.argv[i.argv.index("-tags") + 1], "integration")
        self.assertEqual(i.cwd, repo / mod)
        b = run.build_check_command(f"go-integration:{mod}", "internal/usecase ^T$", f"{mod}/a.go", repo)
        self.assertEqual(b.argv, ["go", "test", "-c", "-o", os.devnull, "-tags", "integration", "./internal/usecase/"])
        self.assertEqual((b.cwd, b.env["GOWORK"]), (repo / mod, "off"))
        self.assertEqual(run.test_file(f"go:{mod}", "internal/usecase ^T$", repo), repo / mod / "internal/usecase")
        self.assertEqual(run.test_file("go", "p ^T$", repo), repo / "backend" / "p")

    def test_admin_commands(self):
        repo = run.REPO
        base = run.package_script(repo, "admin", "test:file")
        a = run.build_command("admin", "tests/x.test.ts my case", repo)
        self.assertEqual(a.cwd, repo / "admin")
        self.assertEqual(base[-1], "--test")
        base = base + ["--test-reporter=tap"]
        self.assertEqual(a.argv, base + ["--test-name-pattern", "my case", "tests/x.test.ts"])
        self.assertEqual(run.build_command("admin", "tests/x.test.ts", repo).argv, base + ["tests/x.test.ts"])
        self.assertIsNone(run.build_check_command("admin", "tests/x.test.ts", "admin/a.ts", repo))
        self.assertEqual(run.test_file("admin", "tests/x.test.ts", repo), repo / "admin" / "tests/x.test.ts")

    def fake_repo(self, admin=None, website=None):
        repo = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, repo)
        for app, scripts in (("admin", {"test:file": "node --import ./x.mjs --test"} if admin is None else admin),
                             ("website", {"test:file": "vitest run --project unit"} if website is None else website)):
            (repo / app).mkdir()
            (repo / app / "package.json").write_text(json.dumps({"scripts": scripts}), encoding="utf-8")
        return repo

    def test_commands_follow_package_scripts(self):
        repo = self.fake_repo(website={"test:file": "vitest run --project=unit"})
        self.assertEqual(run.build_command("admin", "t.ts n", repo).argv,
                         ["node", "--import", "./x.mjs", "--test", "--test-reporter=tap", "--test-name-pattern", "n", "t.ts"])
        self.assertEqual(run.build_command("website", "t.ts n", repo).argv,
                         ["pnpm", "exec", "vitest", "run", "--project=unit", "t.ts", "--reporter=json", "-t=n"])
        (repo / "admin" / "package.json").write_text("{}", encoding="utf-8")
        with self.assertRaises(run.ManifestError):
            run.build_command("admin", "t.ts", repo)

    def test_script_grammar(self):
        accept = {
            "admin": ["node --test", "node --import tsx --test", "node --import tsx --import ./tests/setup/env.mjs --test",
                      "node --import 'a-b/c.mjs' --test"],
            "website": ["vitest run --project unit", "vitest run --project=unit"],
        }
        reject = {
            "admin": [7, ["node"], "", "FOO=1 node --test", "NODE_ENV=test node --test", "node --test && echo x",
                      "node --test; echo", "node --test | cat", "node --test > out", "node $X --test",
                      "pnpm run test:file --test", "tsx --test", "node --test tests/a.test.ts", "node --test 'unterminated",
                      "node tests/a.test.ts --test", "node --import ./setup/*.mjs --test", "node --import --test",
                      "node --import tsx", "node --import -x --test", "node --import tsx --require y --test",
                      "node --import tsx --test --test", "node --import './a b.mjs' --test", "node --import ~/x.mjs --test",
                      "node --import ./a{b,c}.mjs --test", "node --import ./a?.mjs --test", "node --import tsx extra --test",
                      "node --import tsx --test --experimental-x"],
            "website": [7, "", "CI=1 vitest run --project unit", "vitest run --project unit && true",
                        "pnpm run test:file", "node vitest run --project unit", "vitest --project unit",
                        "vitest run --project browser", "vitest run", "vitest run --project unit tests/a.test.ts",
                        "vitest run --project", "vitest run --project unit | cat", "vitest run --project unit --project=browser",
                        "vitest run --project unit --project browser", "vitest run --project unit --", "vitest run --project unit --reporter=dot",
                        "vitest run --reporter=dot --project unit", "vitest run --project=browser", "vitest run --project=unit extra",
                        "pnpm exec vitest run --project unit", "vitest run --project  unit --"],
        }
        for app, scripts in accept.items():
            for script in scripts:
                repo = self.fake_repo(**{app: {"test:file": script}})
                with self.subTest(app=app, accept=script):
                    self.assertEqual(run.package_script(repo, app, "test:file"), shlex.split(script))
        for app, scripts in reject.items():
            for script in scripts:
                repo = self.fake_repo(**{app: {"test:file": script}})
                with self.subTest(app=app, reject=script):
                    with self.assertRaises(run.ManifestError) as cm:
                        run.build_command(app, "t.ts", repo)
                    self.assertIn(f"{app}/package.json", str(cm.exception))
                    self.assertIn("test:file", str(cm.exception))

    def test_validate_fails_when_package_script_invalid(self):
        repo = self.fake_repo(admin={"test:file": "FOO=1 node --test"})
        with mock.patch.object(run, "REPO", repo):
            (repo / "admin" / "tests").mkdir()
            (repo / "admin" / "tests" / "a.test.ts").write_text("t", encoding="utf-8")
            (repo / "admin" / "a.ts").write_text("let a = 1\n", encoding="utf-8")
            m = repo / "m.json"
            m.write_text(json.dumps({"mutants": [{"id": "x", "stack": "admin", "file": "admin/a.ts",
                                                  "old": "a = 1", "new": "a = 2", "test": "tests/a.test.ts n", "why": "w"}]}), encoding="utf-8")
            err = io.StringIO()
            with contextlib.redirect_stdout(io.StringIO()) as out, contextlib.redirect_stderr(err):
                self.assertEqual(run.main(["--validate", str(m)]), 1, err.getvalue())
            self.assertIn("FAIL: x", out.getvalue())
            (repo / "admin" / "package.json").write_text(
                json.dumps({"scripts": {"test:file": "node --test"}}), encoding="utf-8")
            with contextlib.redirect_stdout(io.StringIO()) as out:
                self.assertEqual(run.main(["--validate", str(m)]), 0)

    def test_real_package_scripts_drive_runner(self):
        repo = run.REPO
        admin = run.package_script(repo, "admin", "test:file")
        website = run.package_script(repo, "website", "test:file")
        self.assertEqual(admin, ["node", "--import", "tsx", "--import", "./tests/setup/env.mjs", "--test"])
        self.assertEqual(website, ["vitest", "run", "--project", "unit"])
        self.assertEqual(run.build_command("admin", "a.test.ts N", repo).argv,
                         ["node", "--import", "tsx", "--import", "./tests/setup/env.mjs", "--test",
                          "--test-reporter=tap", "--test-name-pattern", "N", "a.test.ts"])
        self.assertEqual(run.build_command("website", "a.test.ts N", repo).argv,
                         ["pnpm", "exec", "vitest", "run", "--project", "unit", "a.test.ts", "--reporter=json", "-t=N"])
        self.assertEqual(run.build_command("admin", "tests/x.test.ts my case", repo).argv,
                         [*admin, "--test-reporter=tap", "--test-name-pattern", "my case", "tests/x.test.ts"])
        self.assertEqual(run.build_command("website", "a.test.ts my case", repo).argv,
                         ["pnpm", "exec", *website, "a.test.ts", "--reporter=json", "-t=my case"])
        scripts = {a: json.loads((repo / a / "package.json").read_text(encoding="utf-8"))["scripts"]
                   for a in ("admin", "website")}
        self.assertEqual(scripts["website"]["test"], "pnpm run test:file")
        self.assertTrue(scripts["admin"]["test"].startswith("pnpm run test:file "))

    def test_admin_build_error(self):
        self.assertTrue(run.has_build_error("admin", "x.ts:2:18: ERROR: Unexpected \";\"\n  name: 'TransformError'"))
        self.assertTrue(run.has_build_error("admin", "SyntaxError: Unexpected token"))
        self.assertFalse(run.has_build_error("admin", "AssertionError [ERR_ASSERTION]: 1 !== 2\nℹ fail 1"))
        self.assertFalse(run.has_build_error("go:backend/services/x", "TransformError"))

    def test_has_build_error(self):
        self.assertTrue(run.has_build_error("website", "Error: Transform failed with 1 error"))
        self.assertTrue(run.has_build_error("website", "SyntaxError: Unexpected token"))
        self.assertFalse(run.has_build_error("website", "Error: connect ECONNREFUSED"))
        self.assertFalse(run.has_build_error("website", " Tests  1 failed | 3 passed (4)"))
        self.assertFalse(run.has_build_error("go", "FAIL"))


class ProcessTest(Base):
    def test_timeout_kills_process_tree(self):
        pidfile = self.repo / "pid"
        child = self.repo / "child.py"
        child.write_text(f"import os,time\nopen({str(pidfile)!r},'w').write(str(os.getpid()))\ntime.sleep(60)\n", encoding="utf-8")
        code = f"import subprocess,sys,time\nsubprocess.Popen([sys.executable,{str(child)!r}])\ntime.sleep(60)\n"
        with mock.patch.object(run, "TIMEOUT_SECONDS", 2):
            r = run.run_test(run.Command([sys.executable, "-c", code], self.repo, dict(os.environ)))
        self.assertEqual(r, run.TIMEOUT)
        pid = int(pidfile.read_text())
        time.sleep(0.5)
        with self.assertRaises(ProcessLookupError):
            os.kill(pid, 0)

    def test_cannot_start_is_error(self):
        self.assertEqual(run.run_test(run.Command(["/nonexistent-bin"], self.repo, {})), run.ERROR)

    def test_no_tests_after_mutation_is_error(self):
        outcomes = iter([run.PASS, "NO_TESTS"])
        self.assertEqual(run.run_mutant(self.mutant(), self.repo, self.builder, lambda cmd: next(outcomes)), run.ERROR)

    def test_zero_test_detection_fixtures_for_each_stack(self):
        fixtures = {
            "go": ('{"Action":"pass","Package":"x"}\n', ["go", "test", "-json"]),
            "go-integration": ('{"Action":"pass","Package":"x"}\n', ["go", "test", "-json"]),
            "website": ('{"numTotalTests":0,"numPassedTests":0,"numFailedTests":0}', ["vitest", "--reporter=json"]),
            "ts-package:hawkr-api-ts": ('{"numTotalTests":0,"numPassedTests":0,"numFailedTests":0}', ["vitest", "--reporter=json"]),
            "admin": ("# tests 0\n# pass 0\n# fail 0\n", ["node", "--test"]),
        }
        for stack, (fixture, argv) in fixtures.items():
            with self.subTest(stack=stack):
                code = f"import sys;sys.stdout.write({fixture!r})"
                cmd = run.Command([sys.executable, "-c", code, *argv], self.repo, dict(os.environ), stack)
                self.assertEqual(run.run_test(cmd), "NO_TESTS")

    def test_nonzero_test_count_fixtures_for_each_stack(self):
        fixtures = {
            "go": ('{"Action":"pass","Test":"TestOne"}\n', ["go", "test", "-json"]),
            "go-integration": ('{"Action":"pass","Test":"TestOne"}\n', ["go", "test", "-json"]),
            "website": ('{"numTotalTests":1,"numPassedTests":1,"numFailedTests":0}', ["vitest", "--reporter=json"]),
            "ts-package:hawkr-api-ts": ('{"numTotalTests":1,"numPassedTests":1,"numFailedTests":0}', ["vitest", "--reporter=json"]),
            "admin": ("# tests 1\n# pass 1\n# fail 0\n", ["node", "--test"]),
        }
        for stack, (fixture, argv) in fixtures.items():
            with self.subTest(stack=stack):
                code = f"import sys;sys.stdout.write({fixture!r})"
                cmd = run.Command([sys.executable, "-c", code, *argv], self.repo, dict(os.environ), stack)
                self.assertEqual(run.run_test(cmd), run.PASS)

    def test_vitest_reads_fresh_json_report_file(self):
        report = self.repo / ".vitest" / "json" / "output.json"
        report.parent.mkdir(parents=True)
        report.write_text('{"numTotalTests":1,"numPassedTests":1,"numFailedTests":0}', encoding="utf-8")
        code = "import pathlib; p=pathlib.Path('.vitest/json/output.json'); p.parent.mkdir(parents=True, exist_ok=True); p.write_text('{\\\"numTotalTests\\\":0,\\\"numPassedTests\\\":0,\\\"numFailedTests\\\":0}')"
        cmd = run.Command([sys.executable, "-c", code, "vitest", "--reporter=json"], self.repo, dict(os.environ), "website")
        self.assertEqual(run.run_test(cmd), "NO_TESTS")
        self.assertFalse(report.exists())

    def test_nonzero_vitest_exit_with_zero_tests_is_no_tests(self):
        code = "import pathlib,sys; p=pathlib.Path('.vitest/json/output.json'); p.parent.mkdir(parents=True, exist_ok=True); p.write_text('{\\\"numTotalTests\\\":0,\\\"numPassedTests\\\":0,\\\"numFailedTests\\\":0}'); sys.exit(1)"
        cmd = run.Command([sys.executable, "-c", code, "vitest", "--reporter=json"], self.repo, dict(os.environ), "website")
        self.assertEqual(run.run_test(cmd), "NO_TESTS")


SWIFT_PASSED = """Build complete! (0.85 sec)
\u25c7 Test run started.
\u25c7 Suite HomeModelTests started.
\u25c7 Test startsLoading() started.
\u2714 Test startsLoading() passed after 0.001 seconds.
\u2714 Suite HomeModelTests passed after 0.001 seconds.
\u2714 Test run with 1 test in 1 suite passed after 0.001 seconds.
"""
SWIFT_FAILED = """\u25c7 Test run started.
\u2718 Test startsLoading() recorded an issue at HomeModelTests.swift:18:5: Expectation failed: model.state == .empty
\u2714 Test isEmptyWithoutCollectionBlocks() passed after 0.006 seconds.
\u2718 Test startsLoading() failed after 0.006 seconds with 1 issue.
\u2718 Test keepsLoadingWhenTheTaskIsCancelled() failed after 0.006 seconds with 1 issue.
\u2718 Suite HomeModelTests failed after 0.007 seconds with 2 issues.
\u2718 Test run with 7 tests in 1 suite failed after 0.007 seconds with 2 issues.
"""
SWIFT_COMPILE_FAILED = """Building for debugging...
error: SwiftCompile normal arm64 failed with a nonzero exit code.
/r/ios/HawkrKit/Tests/HawkrKitTests/HomeModelTests.swift:88:19: \x1b[1;31merror: \x1b[1;39mcannot convert value of type 'String' to specified type 'Int'\x1b[0;0m
error: Build failed
error: fatalError
"""
SWIFT_NO_MATCH = """Building for debugging...
Build complete! (0.78 sec)
warning: No matching test cases were run
"""
SWIFT_CRASHED = """Build complete! (1.08 sec)
error: Process 'swiftpm-testing-helper' exited with unexpected signal code 5
\u25c7 Test run started.
\u25c7 Test crash() started.
L/l.swift:1: Fatal error: Unexpectedly found nil while unwrapping an Optional value
Note: Some test targets reported failures:
"""
SWIFT_SKIPPED = """\u25c7 Test run started.
\u279c Test off() skipped: "x"
\u2714 Test run with 1 test in 1 suite passed after 0.001 seconds.
"""
SWIFT_STACK = "swift-package:HawkrKit"


class SwiftStackTest(Base):
    def outcome(self, output, code):
        script = f"import sys;sys.stdout.write({output!r});sys.exit({code})"
        program = [sys.executable, "-c", script]
        real = subprocess.Popen
        with mock.patch.object(run.subprocess, "Popen", lambda argv, **kw: real(program, **kw)):
            return run.run_test(run.Command(["swift", "test"], self.repo, dict(os.environ), SWIFT_STACK))

    def test_commands(self):
        repo = Path("/r")
        flags = ["--package-path", "HawkrKit", "--scratch-path", ".build/kit", "--force-resolved-versions"]
        selector = "Tests/HawkrKitTests/HomeModelTests.swift HomeModelTests/startsLoading"
        test = run.build_command(SWIFT_STACK, selector, repo)
        self.assertEqual(test.argv, ["swift", "test", *flags, "--filter", "HomeModelTests/startsLoading"])
        self.assertEqual(test.cwd, repo / "ios")
        build = run.build_check_command(SWIFT_STACK, selector, "ios/HawkrKit/Sources/a.swift", repo)
        self.assertEqual(build.argv, ["swift", "build", "--build-tests", *flags])
        self.assertEqual(build.cwd, repo / "ios")
        self.assertEqual(run.test_file(SWIFT_STACK, selector, repo),
                         repo / "ios/HawkrKit/Tests/HawkrKitTests/HomeModelTests.swift")
        self.assertTrue(run.valid_stack(SWIFT_STACK))
        self.assertFalse(run.valid_stack("swift-package:Other"))

    def test_selector_needs_a_filter(self):
        with self.assertRaises(run.ManifestError):
            run.build_command(SWIFT_STACK, "Tests/a.swift", self.repo)
        self.assertIsNotNone(run.check_mutant(self.mutant(stack=SWIFT_STACK, test="src.txt"), self.repo))

    def test_passed_output(self):
        self.assertEqual(self.outcome(SWIFT_PASSED, 0), run.PASS)

    def test_failed_output(self):
        self.assertEqual(self.outcome(SWIFT_FAILED, 1), "FAIL")
        self.assertEqual(run.test_counts(SWIFT_STACK, SWIFT_FAILED), (5, 2))

    def test_compile_error_output(self):
        self.assertEqual(self.outcome(SWIFT_COMPILE_FAILED, 1), run.BUILD_ERROR)

    def test_no_matching_test_output_with_exit_zero(self):
        self.assertEqual(self.outcome(SWIFT_NO_MATCH, 0), run.NO_TESTS)

    def test_skipped_test_does_not_count(self):
        self.assertEqual(self.outcome(SWIFT_SKIPPED, 0), run.NO_TESTS)

    def test_mutant_results(self):
        passed = (SWIFT_PASSED, 0)
        for name, after, want in (
            ("killed", (SWIFT_FAILED, 1), run.KILLED),
            ("survived", passed, run.SURVIVED),
            ("build", (SWIFT_COMPILE_FAILED, 1), run.BUILD_FAILED),
            ("no tests", (SWIFT_NO_MATCH, 0), run.ERROR),
            ("crash", (SWIFT_CRASHED, 1), run.ERROR),
        ):
            with self.subTest(name):
                outputs = iter([passed, after])
                runner = lambda cmd: self.outcome(*next(outputs))
                self.assertEqual(run.run_mutant(self.mutant(), self.repo, self.builder, runner), want)

    def test_red_or_empty_baseline_is_error(self):
        for output, code in ((SWIFT_FAILED, 1), (SWIFT_NO_MATCH, 0)):
            with self.subTest(code=code):
                runner = lambda cmd: self.outcome(output, code)
                self.assertEqual(run.run_mutant(self.mutant(), self.repo, self.builder, runner), run.ERROR)


class BuildCheckOutcomeTest(Base):
    def outcome(self, build_result):
        def runner(cmd):
            return build_result if cmd.argv[0] == "build" else "PASS"
        bb = lambda stack, sel, file, repo: run.Command(["build"], repo, {})
        return run.run_mutant(self.mutant(), self.repo, self.builder, runner, bb)

    def test_mapping(self):
        self.assertEqual(self.outcome(run.TIMEOUT), run.TIMEOUT)
        self.assertEqual(self.outcome(run.ERROR), run.ERROR)
        self.assertEqual(self.outcome("FAIL"), run.BUILD_FAILED)


class CompileTest(Base):
    def setUp(self):
        super().setUp()
        self.src = self.repo / "backend/internal/x/a.go"
        self.src.parent.mkdir(parents=True)
        self.src.write_text("alpha beta\n", encoding="utf-8")

    def go_mutant(self, **kw):
        return self.mutant(**{"file": "backend/internal/x/a.go", "test": "internal/x ^T$", **kw})

    def compile(self, mutants, runner):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = run.execute_compile(mutants, self.repo, runner)
        self.assertEqual(self.src.read_text(encoding="utf-8"), "alpha beta\n")
        return code, out.getvalue()

    def test_broken_mutant_fails_and_is_named(self):
        code, out = self.compile([self.go_mutant()], lambda cmd: "FAIL" if "-overlay" in cmd.argv else "PASS")
        self.assertEqual(code, 1)
        self.assertIn("BUILD-FAILED: m", out)
        self.assertIn("0/1 編譯通過", out)

    def test_build_sees_the_mutant_through_an_overlay_and_the_tree_stays_untouched(self):
        seen = []

        def runner(cmd):
            overlay = json.loads(Path(cmd.argv[cmd.argv.index("-overlay") + 1]).read_text(encoding="utf-8"))
            [(target, replacement)] = overlay["Replace"].items()
            seen.append((target, Path(replacement).read_text(encoding="utf-8"),
                         self.src.read_text(encoding="utf-8"), cmd.argv[-1], "integration" in cmd.argv, cmd.cwd))
            return "PASS"

        code, out = self.compile([self.go_mutant(stack="go-integration")], runner)
        self.assertEqual(code, 0)
        self.assertEqual(seen, [(str(self.src.resolve()), "alpha MUTATED\n", "alpha beta\n", "./internal/x/", True,
                                 self.repo.resolve() / "backend")])
        self.assertIn("1/1 編譯通過", out)

    def test_every_mutant_is_reported_in_manifest_order(self):
        mutants = [self.go_mutant(id=f"m{i}", new=f"N{i}") for i in range(6)]

        def runner(cmd):
            if "-overlay" not in cmd.argv:
                return "PASS"
            overlay = json.loads(Path(cmd.argv[cmd.argv.index("-overlay") + 1]).read_text(encoding="utf-8"))
            text = Path(next(iter(overlay["Replace"].values()))).read_text(encoding="utf-8")
            return "FAIL" if "N3" in text else "PASS"

        code, out = self.compile(mutants, runner)
        self.assertEqual(code, 1)
        self.assertEqual([ln.split(":")[0] + ln.split(":")[1].split()[0] for ln in out.splitlines()
                          if ln.startswith(("PASS:", "BUILD-FAILED:"))],
                         ["PASSm0", "PASSm1", "PASSm2", "BUILD-FAILEDm3", "PASSm4", "PASSm5"])

    def test_package_that_never_compiled_is_an_error_not_a_broken_mutant(self):
        calls = []
        code, out = self.compile([self.go_mutant(id="a"), self.go_mutant(id="b")],
                                 lambda cmd: calls.append("-overlay" in cmd.argv) or "FAIL")
        self.assertEqual(code, 1)
        self.assertIn("ERROR: a", out)
        self.assertIn("ERROR: b", out)
        self.assertNotIn("BUILD-FAILED", out)
        self.assertIn("沒套用 mutant 也編譯不過", out)
        self.assertEqual(calls.count(False), 1)

    def test_stale_old_is_apply_failed(self):
        code, out = self.compile([self.go_mutant(old="gone")], lambda cmd: self.fail("runner called"))
        self.assertEqual(code, 1)
        self.assertIn("APPLY-FAILED: m", out)

    def test_files_without_a_go_build_are_skipped(self):
        mutants = [self.go_mutant(id="web", stack="website"), self.mutant(id="sql", file="src.txt")]
        code, out = self.compile(mutants, lambda cmd: self.fail("runner called"))
        self.assertEqual(code, 0)
        self.assertIn("0/2 編譯通過，略過 2", out)

    @unittest.skipUnless(shutil.which("go"), "需要 go")
    def test_real_go_rejects_a_mutant_that_leaves_a_variable_unused(self):
        (self.repo / "backend/go.mod").write_text("module example.com/m\n\ngo 1.21\n", encoding="utf-8")
        self.src.write_text("package x\n\nfunc F(v int) bool {\n\tw := v + 1\n\treturn w > 1\n}\n", encoding="utf-8")
        broken = self.go_mutant(old="w > 1", new="true")
        fine = self.go_mutant(old="w > 1", new="w > 2")
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(run.execute_compile([broken], self.repo), 1)
            self.assertEqual(run.execute_compile([fine], self.repo), 0)


class ChangedSinceTest(Base):
    def git(self, *args):
        env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        subprocess.run(["git", "-C", str(self.repo), "-c", "user.name=t", "-c", "user.email=t@example.com",
                        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", *args],
                       check=True, capture_output=True, env=env)

    def entry(self, id, new="N"):
        return dict(id=id, stack="go", file="src.txt", old="beta", new=new, test="x", why="w")

    def test_only_new_and_edited_mutants_are_kept(self):
        self.git("init", "-q")
        old = self.manifest({"mutants": [self.entry("same"), self.entry("edited")]})
        self.git("add", "m.json")
        self.git("commit", "-qm", "x")
        self.manifest({"mutants": [self.entry("same"), self.entry("edited", "M"), self.entry("added")]})
        fresh = self.manifest({"mutants": [self.entry("other")]}, "n.json")
        mutants = run.select([str(old), str(fresh)], None)
        self.assertEqual([m.id for m in run.changed_since(mutants, "HEAD", self.repo)], ["edited", "added", "other"])

    def test_unreadable_old_manifest_counts_every_mutant_as_new(self):
        self.git("init", "-q")
        path = self.repo / "m.json"
        for broken in ("{not json", "[]", '{"mutants": 3}'):
            with self.subTest(broken=broken):
                path.write_text(broken, encoding="utf-8")
                self.git("add", "m.json")
                self.git("commit", "-qm", "x")
                self.manifest({"mutants": [self.entry("a")]})
                mutants = run.select([str(path)], None)
                self.assertEqual([m.id for m in run.changed_since(mutants, "HEAD", self.repo)], ["a"])

    def test_unknown_ref_is_an_error(self):
        self.git("init", "-q")
        path = self.manifest({"mutants": [self.entry("a")]})
        with self.assertRaises(run.ManifestError):
            run.changed_since(run.select([str(path)], None), "no-such-ref", self.repo)

    def test_nothing_changed_is_success(self):
        path = self.manifest({"mutants": [self.entry("a")]})
        with mock.patch.object(run, "changed_since", return_value=[]):
            self.assertEqual(run.main(["--compile", "--changed-since", "HEAD", str(path)]), 0)


class PrePushScriptTest(Base):
    SCRIPT = run.REPO / "scripts/pre-push-mutation-compile.sh"

    def setUp(self):
        super().setUp()
        stub = self.repo / "bin"
        stub.mkdir()
        for name, body in (("python3", 'echo "RUN $*"'), ("go", "exit 0")):
            (stub / name).write_text(f"#!/bin/sh\n{body}\n", encoding="utf-8")
            (stub / name).chmod(0o755)
        self.env = {k: v for k, v in os.environ.items() if not k.startswith(("GIT_", "PRE_COMMIT_"))}
        self.env["PATH"] = f"{stub}{os.pathsep}{self.env['PATH']}"
        self.git("init", "-q")
        self.commit("one")
        self.commit("two")

    def git(self, *args):
        return subprocess.run(["git", "-C", str(self.repo), "-c", "user.name=t", "-c", "user.email=t@example.com",
                               "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", *args],
                              check=True, capture_output=True, text=True, env=self.env).stdout.strip()

    def commit(self, text):
        for d in ("mutation/m.json", "backend/a.go"):
            (self.repo / d).parent.mkdir(exist_ok=True)
            (self.repo / d).write_text(text, encoding="utf-8")
        self.git("add", "mutation", "backend")
        self.git("commit", "-qm", text)

    def push(self, **env):
        return subprocess.run(["bash", str(self.SCRIPT), "mutation/m.json"], cwd=self.repo, text=True,
                              capture_output=True, env={**self.env, **env})

    def test_checks_the_range_being_pushed(self):
        base = self.git("rev-parse", "HEAD~1")
        done = self.push(PRE_COMMIT_FROM_REF=base, PRE_COMMIT_TO_REF="HEAD")
        self.assertEqual(done.returncode, 0)
        self.assertIn(f"--compile --changed-since {base} mutation/m.json", done.stdout)
        self.assertEqual(done.stderr, "")

    def test_another_branch_is_not_judged_by_this_checkout(self):
        done = self.push(PRE_COMMIT_FROM_REF="HEAD~1", PRE_COMMIT_TO_REF="HEAD~1")
        self.assertEqual((done.returncode, done.stdout), (0, ""))
        self.assertIn("略過", done.stderr)

    def test_uncommitted_go_or_manifest_changes_are_pointed_out(self):
        (self.repo / "backend/a.go").write_text("dirty", encoding="utf-8")
        done = self.push(PRE_COMMIT_FROM_REF="HEAD~1", PRE_COMMIT_TO_REF="HEAD")
        self.assertIn("RUN", done.stdout)
        self.assertIn("backend/a.go", done.stderr)

    def test_no_comparable_base_does_not_block_the_push(self):
        done = self.push(PRE_COMMIT_TO_REF="HEAD")
        self.assertEqual((done.returncode, done.stdout), (0, ""))
        self.assertIn("略過", done.stderr)


class AtlasSumTest(Base):
    def migration_dir(self):
        d = self.repo / "db" / "migrations"
        d.mkdir(parents=True)
        (d / "20260101000000_a.sql").write_text("CREATE TABLE t (x int NOT NULL);\n", encoding="utf-8")
        (d / "20260102000000_b.sql").write_text("ALTER TABLE t ADD COLUMN y int;\n", encoding="utf-8")
        (d / "atlas.sum").write_text(run.atlas_sum(d), encoding="utf-8")
        return d

    def test_reproduces_committed_sums(self):
        dirs = sorted(run.REPO.glob("backend/**/db/migrations"))
        dirs = [d for d in dirs if (d / "atlas.sum").is_file()]
        self.assertGreater(len(dirs), 0)
        for d in dirs:
            self.assertEqual(run.atlas_sum(d), (d / "atlas.sum").read_text(encoding="utf-8"), str(d))

    def test_mutated_migration_gets_valid_sum_and_restores(self):
        d = self.migration_dir()
        before = {p.name: p.read_bytes() for p in d.iterdir()}
        check = (
            "import sys,pathlib;d=pathlib.Path(sys.argv[1]);sys.path.insert(0,sys.argv[2]);import run;"
            "s=(d/'atlas.sum').read_text();"
            "sys.exit(1 if 'x int)' in (d/'20260101000000_a.sql').read_text() and s==run.atlas_sum(d) and s!=sys.argv[3] else 0)"
        )
        m = self.mutant(file="db/migrations/20260101000000_a.sql", old="x int NOT NULL", new="x int")
        cmd = lambda *a: run.Command([sys.executable, "-c", check, str(d), str(Path(run.__file__).parent), before["atlas.sum"].decode()], self.repo, dict(os.environ))
        self.assertEqual(run.run_mutant(m, self.repo, cmd, run.run_test), run.KILLED)
        self.assertEqual({p.name: p.read_bytes() for p in d.iterdir()}, before)

    def test_non_migration_file_leaves_no_sum_side_effects(self):
        d = self.migration_dir()
        (d / "note.txt").write_text("alpha beta\n", encoding="utf-8")
        before = (d / "atlas.sum").read_bytes()
        check = "import sys;sys.exit(1 if open(sys.argv[1]).read()!=sys.argv[2] else 0)"
        cmd = lambda *a: run.Command([sys.executable, "-c", check, str(d / "atlas.sum"), before.decode()], self.repo, dict(os.environ))
        m = self.mutant(file="db/migrations/note.txt", old="beta", new="MUTATED")
        self.assertEqual(run.run_mutant(m, self.repo, cmd, run.run_test), run.SURVIVED)
        self.assertEqual((d / "atlas.sum").read_bytes(), before)


class GoTestStackTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.repo = Path(self._tmp.name)
        self.pkg = self.repo / "backend" / "internal" / "x"
        self.pkg.mkdir(parents=True)
        (self.pkg / "a_integration_test.go").write_text(
            "//go:build integration\n\npackage x\n\nfunc TestOnlyIntegration(t *testing.T) {}\n"
        )
        (self.pkg / "c_nonintegration_test.go").write_text(
            "//go:build !integration\n\npackage x\n\nfunc TestOnlyNonIntegration(t *testing.T) {}\n"
        )
        (self.pkg / "d_complex_test.go").write_text(
            "//go:build !integration && (linux || darwin)\n\npackage x\n\nfunc TestComplexConstraint(t *testing.T) {}\n"
        )
        (self.pkg / "e_other_tag_test.go").write_text(
            "//go:build integration || windows\n\npackage x\n\nfunc TestOtherTag(t *testing.T) {}\n"
        )
        (self.pkg / "b_test.go").write_text("package x\n\nfunc TestPlainOne(t *testing.T) {}\nfunc TestPlainTwo(t *testing.T) {}\n")

    def tearDown(self):
        self._tmp.cleanup()

    def mutant(self, stack, test):
        return run.Mutant("m", stack, "backend/internal/x/x.go", "a", "b", test, "why", "m.json")

    def test_go_stack_rejects_integration_only_test(self):
        problem = run.go_test_stack_problem(self.mutant("go", "internal/x ^TestOnlyIntegration$"), self.repo)
        self.assertIsNotNone(problem)
        self.assertIn("go-integration", problem)

    def test_go_integration_stack_accepts_integration_test(self):
        self.assertIsNone(run.go_test_stack_problem(self.mutant("go-integration", "internal/x ^TestOnlyIntegration$"), self.repo))

    def test_go_stack_accepts_negated_integration_constraint(self):
        self.assertIsNone(run.go_test_stack_problem(self.mutant("go", "internal/x ^TestOnlyNonIntegration$"), self.repo))

    def test_go_integration_stack_rejects_negated_integration_constraint(self):
        problem = run.go_test_stack_problem(self.mutant("go-integration", "internal/x ^TestOnlyNonIntegration$"), self.repo)
        self.assertIsNotNone(problem)
        self.assertIn("go-integration", problem)

    def test_go_integration_stack_accepts_untagged_test(self):
        self.assertIsNone(run.go_test_stack_problem(self.mutant("go-integration", "internal/x ^TestPlainOne$"), self.repo))

    def test_alternation_selector_matches_any_named_test(self):
        self.assertIsNone(run.go_test_stack_problem(self.mutant("go", "internal/x ^TestPlain(One|Two)$"), self.repo))

    def test_selector_matching_nothing_is_rejected(self):
        self.assertIsNotNone(run.go_test_stack_problem(self.mutant("go", "internal/x ^TestMissing$"), self.repo))

    def test_build_constraint_parser_handles_operators_and_other_tags(self):
        self.assertIsNone(run.go_test_stack_problem(self.mutant("go", "internal/x ^TestComplexConstraint$"), self.repo))
        self.assertIsNotNone(run.go_test_stack_problem(self.mutant("go-integration", "internal/x ^TestComplexConstraint$"), self.repo))
        self.assertIsNone(run.go_test_stack_problem(self.mutant("go", "internal/x ^TestOtherTag$"), self.repo))


if __name__ == "__main__":
    unittest.main()
