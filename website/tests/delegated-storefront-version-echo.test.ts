import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("..", import.meta.url));

const PROFILE_CLIENT = "features/seller-center/profile/SellerProfileClient.tsx";
const BRANDING = "features/seller/components/SellerProfileBranding.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

function etagEffectCode(source: string): string {
	const start = source.indexOf(
		"React.useEffect(() => {\n\t\tif (serverEtag && etag === null)",
	);
	assert.notEqual(
		start,
		-1,
		"找不到採用 etag 的 effect —— 它被改寫或移走了，本檔的述詞要跟著更新",
	);
	const end = source.indexOf("}, [serverEtag, etag]);", start);
	assert.notEqual(end, -1, "effect 的 deps 陣列變了，述詞要跟著更新");
	return source
		.slice(start, end)
		.replace(/\/\*[\s\S]*?\*\//g, "")
		.replace(/\/\/.*$/gm, "");
}

test("商店設定：背景 refetch 的 etag 只在第一次載入與版本衝突之後才被採用", () => {
	const code = etagEffectCode(read(PROFILE_CLIENT));

	assert.match(code, /setEtag\(serverEtag\)/);
	assert.match(
		code,
		/serverEtag && etag === null/,
		"每次 refetch 都採用 etag ＝ 背景 refetch 會把賣家這段期間的修改靜默納為己方版本，樂觀鎖從此不會擋",
	);
	const source = read(PROFILE_CLIENT);
	assert.match(
		source,
		/adoptLatestStore = useVersionConflict\(\{[\s\S]*?await scope\.repos\.storefront\.fetchMyStore\(\)[\s\S]*?adopt: \(latest\) => \{\s*if \(latest\.store\?\.etag\) setEtag\(latest\.store\.etag\)/,
		"版本衝突後要直接讀最新版本取 etag：快取已是最新版本時 query 的 etag 不會再變",
	);
});

test("商店設定：兩條寫入路徑都用自己那一次的回應更新版本", () => {
	const source = read(PROFILE_CLIENT);

	assert.match(
		source,
		/const written = await scope\.repos\.storefront\.updateMyStore\(/,
		"updateMyStore 的回傳值被丟掉 ⇒ 第二次儲存必版本衝突",
	);

	assert.match(
		source,
		/onSaved=\{async \(written\) =>/,
		"onSaved 不收參數 ⇒ finalize 推進的那一格版本回不來",
	);

	assert.equal(
		source.match(/if \(written\.etag\) setEtag\(written\.etag\)/g)?.length,
		2,
		"更新版本的呼叫點應為兩處（儲存商店資訊 ＋ 換圖 finalize）",
	);
});

test("商店預覽：finalize 的版本要往上傳給 onSaved，不是原地丟掉", () => {
	const source = read(BRANDING);

	assert.match(
		source,
		/const written = logo\s*\?\s*await scope\.repos\.storefront\.updateStoreLogo\(/,
		"finalize 的回傳值被丟掉 ⇒ 換完圖再儲存必版本衝突",
	);
	assert.match(source, /await onSaved\(written\)/);
});
