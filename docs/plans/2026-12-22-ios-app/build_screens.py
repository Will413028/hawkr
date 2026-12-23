import csv
import subprocess
import sys
from pathlib import Path

TAG = "flutter-freeze-2026-12-06"
PHASE = {
    "buyer": {
        "home": "本階段步驟 7", "category": "本階段步驟 7", "auth": "本階段步驟 6",
        "address": "延後：購物車與結帳階段", "cart": "延後：購物車與結帳階段",
        "order": "延後：訂單階段；售後畫面等 B8 步驟 11", "review": "延後：訂單階段",
        "chat": "延後：聊天與通知階段", "notification": "延後：聊天與通知階段", "ai_assistant": "延後：採購助手階段",
        "seller": "延後：社群與店家階段", "social": "延後：社群與店家階段", "moderation": "延後：社群與店家階段",
        "member_card": "延後：帳號階段", "wallet": "延後：帳號階段", "settings": "延後：帳號階段",
        "app_update": "延後：第一次 TestFlight 之前", "core": "不做：Flutter 版面元件",
    },
    "seller": {
        "auth": "不做：買賣合一，共用步驟 6 的登入", "app_update": "不做：與買家合併成一個版本門檻",
        "chat": "延後：聊天與通知階段", "notification": "延後：聊天與通知階段", "shared": "不做：Flutter 版面元件",
    },
}
OVERRIDE = {
    "merchant_item_detail_screen": "本階段步驟 8",
    "search_results_screen": "本階段步驟 7",
    "search_screen": "本階段步驟 7",
    "buyer/product_reviews_screen": "本階段步驟 8b",
    "buyer/merchant_screen": "本階段步驟 8b",
    "store_map_webview_screen": "不做：超商取貨地圖，寄送改為賣家自寄（ADR 2026-11-15-fulfillment-seller-managed-shipping）",
    "store_pickup_form_screen": "不做：超商取貨表單，寄送改為賣家自寄（ADR 2026-11-15-fulfillment-seller-managed-shipping）",
}
out = csv.writer(sys.stdout, lineterminator="\n")
out.writerow(["app", "screen", "去向"])
for app in ("buyer", "seller"):
    names = subprocess.run(["git", "ls-tree", "-r", "--name-only", TAG, f"{app}-app/lib"], capture_output=True, text=True, check=True, cwd=Path(__file__).resolve().parents[3]).stdout.split()
    for path in names:
        if not path.endswith(("_screen.dart", "_page.dart")):
            continue
        parts = path.split("/")
        area = parts[3] if parts[2] == "features" else parts[2]
        name = parts[-1][:-5]
        default = "延後：賣家中心階段" if app == "seller" else ""
        out.writerow([app, path, OVERRIDE.get(f"{app}/{name}") or OVERRIDE.get(name) or PHASE[app].get(area, default)])
