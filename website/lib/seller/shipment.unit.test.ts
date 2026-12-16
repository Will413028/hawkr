import { describe, expect, it } from "vitest";
import {
	shipmentErrorGuidance,
	TCAT_BRANCH_LOOKUP_URL,
} from "@/lib/seller/shipment";

describe("shipmentErrorGuidance", () => {
	it("黑貓寄件地址不在收件範圍：補上聯繫 PayUni / 找站所 / 自行預約引導 + 站所連結", () => {
		const guidance = shipmentErrorGuidance({
			message:
				"呼叫黑貓失敗：處理失敗 (執行失敗 -> E072-寄件地址不在簽約可收貨範圍，請聯繫簽約站所。)",
		});
		expect(guidance).not.toBeNull();
		expect(guidance?.steps.some((step) => step.includes("PayUni"))).toBe(true);
		expect(
			guidance?.links.some((link) => link.href === TCAT_BRANCH_LOOKUP_URL),
		).toBe(true);
	});

	it("其他成因（假日不收件）不顯示地址引導", () => {
		expect(
			shipmentErrorGuidance({
				message: "呼叫黑貓失敗：處理失敗 (執行失敗 -> 假日不受理預約取件。)",
			}),
		).toBeNull();
	});
});
