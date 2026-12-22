import { describe, expect, it } from "vitest";
import { assistantReturnPath, isAssistantConversationId } from "./routes";

const CONVERSATION_ID = "018f3b2e-7c1a-7d4e-9a51-2b6c8d9e0f12";

describe("isAssistantConversationId", () => {
	it("只收伺服器發的 UUID", () => {
		expect(isAssistantConversationId(CONVERSATION_ID)).toBe(true);
		expect(isAssistantConversationId(CONVERSATION_ID.toUpperCase())).toBe(true);
		for (const segment of [
			"843856384063471760",
			"demo",
			"new",
			"procurement",
			`${CONVERSATION_ID}x`,
			"",
		]) {
			expect(isAssistantConversationId(segment)).toBe(false);
		}
	});
});

describe("assistantReturnPath", () => {
	it("有對話就回到該對話", () => {
		expect(assistantReturnPath(CONVERSATION_ID, "req-1")).toBe(
			`/account/messages/assistant/${CONVERSATION_ID}`,
		);
	});

	it("只有 requestId 時回到採購頁並帶上它", () => {
		expect(assistantReturnPath(null, "a b&c")).toBe(
			"/account/messages/assistant/procurement?requestId=a%20b%26c",
		);
	});

	it("兩者都沒有時回到採購頁", () => {
		expect(assistantReturnPath(null, null)).toBe(
			"/account/messages/assistant/procurement",
		);
	});
});
