import assert from "node:assert/strict";
import test from "node:test";
import { toObjectKey } from "../lib/media/cdn";
import {
	fromEditorData,
	toEditorData,
} from "../lib/products/descriptionEditorJs";

const KEY = "public/product/2685914682/20260718/f8d18047.png";
const DISPLAY_URL = `https://test-media.example.com/i/original/${KEY}`;

test("toObjectKey peels our media URLs and refuses everything it cannot own", () => {
	assert.equal(toObjectKey(KEY), KEY);
	assert.equal(toObjectKey(DISPLAY_URL), KEY);
	assert.equal(
		toObjectKey(`https://test-media.example.com/i/detail/${KEY}`),
		KEY,
	);
	assert.equal(toObjectKey(` ${DISPLAY_URL} `), KEY);
	assert.equal(toObjectKey(`/${KEY}`), KEY);

	assert.equal(toObjectKey("https://lh3.googleusercontent.com/a/x=s96-c"), "");
	assert.equal(toObjectKey("blob:https://web-dev.example.com/uuid"), "");
	assert.equal(toObjectKey("data:image/png;base64,AAAA"), "");
	assert.equal(toObjectKey("/placeholders/post.svg"), "");
	assert.equal(toObjectKey(undefined), "");
	assert.equal(toObjectKey(""), "");
	assert.equal(toObjectKey(`${DISPLAY_URL}?sig=abc`), "");
});

test("a freshly uploaded description image sends a bare imageKey, never the URL", () => {
	const blocks = fromEditorData({
		blocks: [
			{
				id: "blk-new",
				type: "image",
				data: {
					file: { url: DISPLAY_URL, stagedToken: "staged-abc" },
					caption: "新上傳",
				},
			},
		],
	} as never).blocks;

	assert.equal(blocks.length, 1);
	assert.equal(blocks[0].imageKey, KEY);
	assert.equal(blocks[0].stagedToken, "staged-abc");
	assert.ok(
		!blocks[0].imageKey?.startsWith("http"),
		"a full URL in imageKey is what pollutes the DB — Gateway stores it verbatim",
	);
});

test("an already-polluted row is repaired on the next save instead of round-tripping", () => {
	const editorData = toEditorData({
		version: "1.0",
		blocks: [
			{
				type: "image",
				id: "blk-dirty",
				imageKey: DISPLAY_URL,
				imageUrl: DISPLAY_URL,
			},
		],
	});
	const back = fromEditorData(editorData);
	assert.equal(back.blocks[0].imageKey, KEY);
});

test("a foreign image is dropped rather than written into imageKey", () => {
	const blocks = fromEditorData({
		blocks: [
			{
				id: "blk-foreign",
				type: "image",
				data: { file: { url: "https://evil.example.com/x.png" }, caption: "" },
			},
		],
	} as never).blocks;

	assert.equal(blocks.length, 1);
	assert.equal(blocks[0].imageKey, undefined);
});

test("an unchanged saved block round-trips byte-for-byte", () => {
	const original = {
		version: "1.0",
		blocks: [
			{
				type: "image" as const,
				id: "blk-0",
				assetId: "872530103878698664",
				imageKey: KEY,
				imageUrl: DISPLAY_URL,
				alt: "說明",
			},
		],
	};
	const back = fromEditorData(toEditorData(original));
	assert.equal(back.blocks[0].imageKey, KEY);
	assert.equal(back.blocks[0].assetId, "872530103878698664");
	assert.equal(back.blocks[0].alt, "說明");
});

test("只給舊欄名（objectKey / url）的 image block 讀不出任何東西", () => {
	const back = fromEditorData(
		toEditorData({
			version: "1.0",
			blocks: [
				{
					type: "image",
					id: "blk-legacy",
					objectKey: KEY,
					url: DISPLAY_URL,
				} as never,
			],
		}),
	);
	assert.equal(back.blocks.length, 0);
});
