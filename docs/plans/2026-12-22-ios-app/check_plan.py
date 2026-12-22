import csv
import re
import subprocess
import sys
from pathlib import Path

here = Path(__file__).resolve().parent
errors = []
fresh = subprocess.run([sys.executable, str(here / "build_screens.py")], capture_output=True, text=True, check=True).stdout
if fresh != (here / "screens.csv").read_text(encoding="utf-8"):
    errors.append("screens.csv 與 build_screens.py 的輸出不同")
for row in csv.DictReader(fresh.splitlines()):
    if not row["去向"]:
        errors.append(f"沒有去向：{row['screen']}")
plan = here.with_suffix(".md").read_text(encoding="utf-8")
for phase in sorted({m for row in csv.DictReader(fresh.splitlines()) for m in re.findall(r"延後：([^；]+)階段", row["去向"])}):
    deferred = plan.split("- 延後", 1)[1].split("## 步驟", 1)[0]
    if not all(word in deferred for word in phase.split("與")):
        errors.append(f"screens.csv 延後的「{phase}」不在計畫的延後清單")
body = plan.split("## 步驟", 1)[1].split("## 決定", 1)[0]
for block in re.split(r"\n(?=- \[[ x]\] \*\*)", body)[1:]:
    title = block.split("\n", 1)[0]
    if "被擋於" not in title:
        errors.append(f"缺被擋於：{title}")
    for field in ("範圍", "消費端", "不能動", "驗收", "停止條件"):
        if f"- {field}：" not in block and "收尾" not in title:
            errors.append(f"缺{field}：{title}")
for block in re.split(r"\n(?=- \*\*D\d+)", plan.split("## 決定", 1)[1].split("## 進度", 1)[0])[1:]:
    if "狀態：" not in block or "結論：" not in block or "（建議）" not in block:
        errors.append(f"決定欄位不全：{block.splitlines()[0]}")
print("\n".join(errors) or "計畫檢查通過")
sys.exit(bool(errors))
