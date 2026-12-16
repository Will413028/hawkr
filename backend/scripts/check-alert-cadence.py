#!/usr/bin/env python3
import re
import sys
from pathlib import Path

import yaml

REPO = Path(__file__).resolve().parent.parent
RULES_DIR = REPO / "monitoring" / "prometheus" / "rules"
AM_CONFIG = REPO / "monitoring" / "alertmanager" / "config.yml"

ALLOWED_CADENCES = {"daily"}


def rel(path):
    try:
        return path.relative_to(REPO)
    except ValueError:
        return path
ISSUE_RE = re.compile(r"#\d{3,}")
ALERTNAME_ROUTE_EXEMPT = {"Watchdog"}


def collect_cadence_alerts(errors):
    if not RULES_DIR.is_dir():
        errors.append(f"[結構] 規則目錄不存在：{rel(RULES_DIR)}")
        return []

    files = sorted(RULES_DIR.glob("*.yml")) + sorted(RULES_DIR.glob("*.yaml"))
    if not files:
        errors.append(f"[結構] {rel(RULES_DIR)} 內沒有任何規則檔")
        return []

    found = []
    for f in files:
        doc = yaml.safe_load(f.read_text(encoding="utf-8")) or {}
        for group in doc.get("groups") or []:
            for rule in group.get("rules") or []:
                name = rule.get("alert")
                if not name:
                    continue
                labels = rule.get("labels") or {}
                if "cadence" not in labels:
                    continue
                anns = rule.get("annotations") or {}
                found.append(
                    (
                        f.name,
                        name,
                        str(labels["cadence"]),
                        str(labels.get("severity", "")),
                        " ".join(str(v) for v in anns.values()),
                        {k: str(v) for k, v in labels.items()},
                    )
                )
    return found


def collect_am_routes(errors):
    if not AM_CONFIG.is_file():
        errors.append(f"[結構] Alertmanager 設定不存在：{rel(AM_CONFIG)}")
        return None, set(), [], set()

    cfg = yaml.safe_load(AM_CONFIG.read_text(encoding="utf-8")) or {}
    cadences, alertname_routes, envs = set(), [], set()

    def walk(route):
        m = route.get("match") or {}
        me = route.get("match_re") or {}
        if "cadence" in m:
            cadences.add(str(m["cadence"]))
        if "env" in m:
            envs.add(str(m["env"]))
        an = m.get("alertname") or me.get("alertname")
        if an and route.get("repeat_interval") and route.get("receiver") != "blackhole":
            if str(an) not in ALERTNAME_ROUTE_EXEMPT:
                alertname_routes.append(str(an))
        for child in route.get("routes") or []:
            walk(child)

    root = cfg.get("route")
    if not root:
        errors.append("[結構] Alertmanager 設定沒有 route 區塊")
        return None, set(), [], set()
    walk(root)
    return root, cadences, alertname_routes, envs


def resolve_route(root, labels):
    node = root
    while True:
        for child in node.get("routes") or []:
            m = child.get("match") or {}
            if m and all(str(labels.get(k)) == str(v) for k, v in m.items()):
                node = child
                break
        else:
            return node


def check():
    errors = []
    alerts = collect_cadence_alerts(errors)
    root, declared, alertname_routes, envs = collect_am_routes(errors)

    used = set()
    for fname, name, cadence, severity, anns, labels in alerts:
        used.add(cadence)
        where = f"{fname} :: {name}"
        if cadence not in ALLOWED_CADENCES:
            errors.append(
                f"[門檻1] {where}：cadence={cadence!r} 不在允許集合 {sorted(ALLOWED_CADENCES)}。"
                "打錯字不會報錯，只會讓 label 靜默無效（照原頻率投遞）。"
            )
        if not ISSUE_RE.search(anns):
            errors.append(
                f"[門檻2] {where}：annotations 沒有 issue 編號（#NNNN）。"
                "降頻的正當性來自『有人在追這件事』；沒有票就該讓它吵。"
            )
        if severity == "critical":
            errors.append(
                f"[門檻3] {where}：critical 不得降頻。"
                "critical 的定義就是要立刻處理——需要降頻代表 severity 標錯了，改 severity 而不是改節奏。"
            )

    if root is not None:
        for fname, name, cadence, severity, _anns, labels in alerts:
            for env in sorted(envs) or [None]:
                probe = dict(labels)
                probe["alertname"] = name
                if env is not None:
                    probe["env"] = env
                landed = resolve_route(root, probe)
                if "cadence" not in (landed.get("match") or {}):
                    errors.append(
                        f"[門檻4] {fname} :: {name}（env={env}）：走完 route 樹之後**沒有**落在 cadence 子 route "
                        f"⇒ 這條告警在該 env 仍照 repeat_interval={landed.get('repeat_interval', '繼承上層')} 投遞，"
                        f"cadence label 對它完全沒有作用而且靜默。"
                        f"請在 {rel(AM_CONFIG)} 對應的 route 底下補 cadence 子 route。"
                    )
    for c in sorted(declared - used):
        errors.append(
            f"[門檻5] Alertmanager 宣告了 cadence={c!r} 的 route，但沒有任何告警在用 ⇒ 死設定，請移除。"
        )
    for an in sorted(set(alertname_routes)):
        errors.append(
            f"[門檻6] Alertmanager 用 alertname={an!r} 做降頻 route。"
            "降頻一律走 cadence label（才會被本 gate 的門檻 1–3 檢查到）；alertname 白名單繞過全部門檻。"
        )
    return errors, alerts


SELF_TEST_CASES = [
    ("值打錯字", {"alert": "X", "labels": {"cadence": "hourly", "severity": "warning"},
                  "annotations": {"description": "見 #1234"}}, "門檻1"),
    ("沒有 issue", {"alert": "X", "labels": {"cadence": "daily", "severity": "warning"},
                    "annotations": {"description": "這條很吵"}}, "門檻2"),
    ("critical 降頻", {"alert": "X", "labels": {"cadence": "daily", "severity": "critical"},
                       "annotations": {"description": "見 #1234"}}, "門檻3"),
]


def self_test():
    import tempfile

    global RULES_DIR, AM_CONFIG
    real_rules, real_am = RULES_DIR, AM_CONFIG
    failures = []
    try:
        for desc, rule, want in SELF_TEST_CASES:
            with tempfile.TemporaryDirectory() as d:
                RULES_DIR = Path(d) / "rules"
                RULES_DIR.mkdir()
                (RULES_DIR / "t.yml").write_text(
                    yaml.safe_dump({"groups": [{"name": "g", "rules": [rule]}]}), encoding="utf-8"
                )
                AM_CONFIG = Path(d) / "am.yml"
                AM_CONFIG.write_text(
                    yaml.safe_dump(
                        {"route": {"receiver": "r", "routes": [
                            {"match": {"cadence": "daily"}, "repeat_interval": "24h"},
                            {"match": {"cadence": "hourly"}, "repeat_interval": "24h"},
                        ]}}
                    ),
                    encoding="utf-8",
                )
                errs, _ = check()
                if not any(want in e for e in errs):
                    failures.append(f"變異「{desc}」未被 {want} 抓到；實際錯誤：{errs}")

        with tempfile.TemporaryDirectory() as d:
            RULES_DIR = Path(d) / "rules"
            RULES_DIR.mkdir()
            (RULES_DIR / "t.yml").write_text(
                yaml.safe_dump({"groups": [{"name": "g", "rules": [
                    {"alert": "X", "labels": {"cadence": "daily", "severity": "warning"},
                     "annotations": {"description": "見 #1234"}}]}]}), encoding="utf-8")
            AM_CONFIG = Path(d) / "am.yml"
            AM_CONFIG.write_text(yaml.safe_dump({"route": {"receiver": "r"}}), encoding="utf-8")
            errs, _ = check()
            if not any("門檻4" in e for e in errs):
                failures.append(f"變異「label 完全沒人接」未被門檻4 抓到；實際：{errs}")

        with tempfile.TemporaryDirectory() as d:
            RULES_DIR = Path(d) / "rules"
            RULES_DIR.mkdir()
            (RULES_DIR / "t.yml").write_text(
                yaml.safe_dump({"groups": [{"name": "g", "rules": [
                    {"alert": "X", "labels": {"cadence": "daily", "severity": "warning",
                                              "channel": "business"},
                     "annotations": {"description": "見 #1234"}}]}]}), encoding="utf-8")
            AM_CONFIG = Path(d) / "am.yml"
            AM_CONFIG.write_text(yaml.safe_dump({"route": {"receiver": "root", "routes": [
                {"match": {"channel": "business", "env": "dev"}, "receiver": "dev-ch",
                 "repeat_interval": "2h",
                 "routes": [{"match": {"cadence": "daily"}, "repeat_interval": "24h"}]},
                {"match": {"channel": "business", "env": "prod"}, "receiver": "prod-ch",
                 "repeat_interval": "30m"},
            ]}}), encoding="utf-8")
            errs, _ = check()
            if not any("門檻4" in e and "env=prod" in e for e in errs):
                failures.append(f"變異「只補了 dev、漏掉 prod」未被門檻4 抓到；實際：{errs}")
            if any("env=dev" in e for e in errs):
                failures.append(f"門檻4 對已正確設定的 dev 誤報；實際：{errs}")

        with tempfile.TemporaryDirectory() as d:
            RULES_DIR = Path(d) / "rules"
            RULES_DIR.mkdir()
            (RULES_DIR / "t.yml").write_text(
                yaml.safe_dump({"groups": [{"name": "g", "rules": []}]}), encoding="utf-8")
            AM_CONFIG = Path(d) / "am.yml"
            AM_CONFIG.write_text(yaml.safe_dump({"route": {"receiver": "r", "routes": [
                {"match": {"alertname": "TooNoisy"}, "receiver": "x", "repeat_interval": "24h"}]}}),
                encoding="utf-8")
            errs, _ = check()
            if not any("門檻6" in e for e in errs):
                failures.append(f"變異「alertname 降頻」未被門檻6 抓到；實際：{errs}")

        with tempfile.TemporaryDirectory() as d:
            RULES_DIR = Path(d) / "rules"
            RULES_DIR.mkdir()
            (RULES_DIR / "t.yml").write_text(
                yaml.safe_dump({"groups": [{"name": "g", "rules": [
                    {"alert": "X", "labels": {"cadence": "daily", "severity": "warning",
                                              "channel": "business"},
                     "annotations": {"description": "見 #1234"}}]}]}), encoding="utf-8")
            AM_CONFIG = Path(d) / "am.yml"
            AM_CONFIG.write_text(yaml.safe_dump({"route": {"receiver": "root", "routes": [
                {"match": {"channel": "business", "env": "dev"}, "receiver": "dev-ch",
                 "repeat_interval": "2h",
                 "routes": [{"match": {"cadence": "daily"}, "repeat_interval": "24h"}]},
                {"match": {"channel": "business", "env": "prod"}, "receiver": "prod-ch",
                 "repeat_interval": "30m",
                 "routes": [{"match": {"cadence": "daily"}, "repeat_interval": "24h"}]},
            ]}}), encoding="utf-8")
            errs, _ = check()
            if errs:
                failures.append(f"合法配置被誤判：{errs}")
    finally:
        RULES_DIR, AM_CONFIG = real_rules, real_am

    if failures:
        print("❌ 自我測試失敗（本 gate 本身沒有鑑別力）：")
        for f in failures:
            print(f"   - {f}")
        return 1
    print(f"✅ 自我測試通過（{len(SELF_TEST_CASES) + 4} 個變異全部轉紅、合法配置為綠）")
    return 0


def main():
    if "--self-test" in sys.argv:
        return self_test()
    errors, alerts = check()
    if errors:
        print("❌ 告警 cadence 門檻未通過：\n")
        for e in errors:
            print(f"   {e}")
        print("\n判準與理由見本檔 docstring。")
        return 1
    print(f"✅ 告警 cadence 門檻通過（{len(alerts)} 條告警宣告了投遞節奏）")
    for fname, name, cadence, severity, _anns, _labels in alerts:
        print(f"   - {name}  cadence={cadence}  severity={severity}  ({fname})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
