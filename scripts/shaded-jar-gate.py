#!/usr/bin/env python3
import argparse
import datetime
import json
import re
import sys
import time
import tomllib
import urllib.error
import urllib.request
import zipfile
from pathlib import Path

OSV_BATCH = "https://api.osv.dev/v1/querybatch"
OSV_VULN = "https://api.osv.dev/v1/vulns/"
VERSIONS_RE = re.compile(r"^META-INF/(?:[^/]*\.)?versions\.properties$")
POM_PROPS_RE = re.compile(r"^META-INF/maven/([^/]+)/([^/]+)/pom\.properties$")
NETTY_VERSION_RE = re.compile(r"^(netty-[\w.-]+)\.version=(\S+)$")


def read_props(text: str) -> dict[str, str]:
    props = {}
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        props[k.strip()] = v.strip()
    return props


def own_coordinates(jar_name: str, poms: list[tuple[str, str, str]]) -> tuple[str, str] | None:
    best = None
    for group, artifact, _ in poms:
        if jar_name.startswith(artifact + "-") and (best is None or len(artifact) > len(best[1])):
            best = (group, artifact)
    return best


def bundled_in_jar(jar_name: str, files: dict[str, str]) -> list[tuple[str, str, str]]:
    poms = []
    for path, text in files.items():
        m = POM_PROPS_RE.match(path)
        if m:
            p = read_props(text)
            poms.append((p.get("groupId", m.group(1)), p.get("artifactId", m.group(2)), p.get("version", "")))
    own = own_coordinates(jar_name, poms)
    out: list[tuple[str, str, str]] = []
    for group, artifact, version in poms:
        if (group, artifact) != own and version:
            out.append((f"{group}:{artifact}", version, f"{jar_name}!pom.properties"))
    own_is_netty = own is not None and own[0] == "io.netty"
    for path, text in files.items():
        if not VERSIONS_RE.match(path) or own_is_netty:
            continue
        for line in text.splitlines():
            m = NETTY_VERSION_RE.match(line.strip())
            if m:
                out.append((f"io.netty:{m.group(1)}", m.group(2), f"{jar_name}!{path}"))
    return out


def scan_jar(path: Path) -> list[tuple[str, str, str]]:
    files: dict[str, str] = {}
    with zipfile.ZipFile(path) as z:
        for name in z.namelist():
            if VERSIONS_RE.match(name) or POM_PROPS_RE.match(name):
                files[name] = z.read(name).decode("utf-8", "replace")
    return bundled_in_jar(path.name, files)


def _as_date(value) -> datetime.date:
    if isinstance(value, datetime.datetime):
        return value.date()
    if isinstance(value, datetime.date):
        return value
    return datetime.date.fromisoformat(str(value)[:10])


def load_ignores(toml_text: str) -> dict[str, datetime.date]:
    data = tomllib.loads(toml_text)
    return {
        e["id"]: _as_date(e["ignoreUntil"]) if "ignoreUntil" in e else datetime.date.max
        for e in data.get("IgnoredVulns", [])
    }


def evaluate(findings: dict[tuple[str, str], list[dict]], ignores: dict[str, datetime.date], today: datetime.date):
    failed: list[tuple[tuple[str, str], str]] = []
    allowed: list[str] = []
    for key, vulns in sorted(findings.items()):
        coord, version = key
        for v in vulns:
            ids = [v["id"], *v.get("aliases", [])]
            hit = next((i for i in ids if i in ignores), None)
            if hit is None:
                failed.append((key, f"{coord}@{version}: {v['id']} 不在 osv-scanner.toml 的 IgnoredVulns"))
            elif ignores[hit] <= today:
                failed.append((key, f"{coord}@{version}: {v['id']}（{hit}）的 ignoreUntil {ignores[hit]} 已過"))
            else:
                until = "不過期" if ignores[hit] == datetime.date.max else f"到 {ignores[hit]}"
                allowed.append(f"{coord}@{version}: {v['id']} 已放行（{hit}，{until}）")
    return failed, allowed


def _retry(fn, attempts: int = 5, base_delay: float = 2.0):
    for n in range(attempts):
        try:
            return fn()
        except urllib.error.HTTPError as e:
            if e.code not in (429, 500, 502, 503, 504) or n == attempts - 1:
                raise
        except (urllib.error.URLError, TimeoutError, ConnectionError):
            if n == attempts - 1:
                raise
        time.sleep(base_delay * 2**n)


def _post(url: str, body: dict) -> dict:
    def call():
        req = urllib.request.Request(url, json.dumps(body).encode(), {"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=60) as r:
            return json.load(r)

    return _retry(call)


def _get(url: str) -> dict:
    def call():
        with urllib.request.urlopen(url, timeout=60) as r:
            return json.load(r)

    return _retry(call)


def query_osv(
    coords: list[tuple[str, str]], ignores: dict[str, datetime.date]
) -> dict[tuple[str, str], list[dict]]:
    result: dict[tuple[str, str], list[dict]] = {}
    for start in range(0, len(coords), 500):
        chunk = coords[start:start + 500]
        queries = [{"package": {"name": n, "ecosystem": "Maven"}, "version": v} for n, v in chunk]
        pending = list(enumerate(queries))
        while pending:
            resp = _post(OSV_BATCH, {"queries": [q for _, q in pending]})
            nxt = []
            for (idx, q), res in zip(pending, resp["results"]):
                key = chunk[idx]
                for vuln in res.get("vulns", []):
                    result.setdefault(key, []).append({"id": vuln["id"]})
                if res.get("next_page_token"):
                    nxt.append((idx, {**q, "page_token": res["next_page_token"]}))
            pending = nxt
    for vulns in result.values():
        for v in vulns:
            if v["id"] not in ignores:
                v["aliases"] = _get(OSV_VULN + v["id"]).get("aliases", [])
    return result


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--jars", required=True)
    ap.add_argument("--config", default=str(Path(__file__).resolve().parent.parent / "osv-scanner.toml"))
    ap.add_argument("--today", default=datetime.date.today().isoformat())
    args = ap.parse_args()

    jars = sorted(Path(args.jars).glob("*.jar"))
    if not jars:
        print(f"::error::{args.jars} 沒有 jar：依賴解析可能失敗")
        return 2
    bundled: dict[tuple[str, str], set[str]] = {}
    for jar in jars:
        for coord, version, source in scan_jar(jar):
            bundled.setdefault((coord, version), set()).add(source)
    print(f"掃了 {len(jars)} 個 jar，找到 {len(bundled)} 個內含的（座標，版本）")
    for (coord, version), sources in sorted(bundled.items()):
        print(f"  {coord}@{version}  <- {', '.join(sorted(sources))}")
    ignores = load_ignores(Path(args.config).read_text())
    findings = query_osv(sorted(bundled), ignores)
    failed, allowed = evaluate(findings, ignores, datetime.date.fromisoformat(args.today))
    for line in allowed:
        print("allow", line)
    for key, message in failed:
        print("::error::" + message + f"（來源：{', '.join(sorted(bundled[key]))}）")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
