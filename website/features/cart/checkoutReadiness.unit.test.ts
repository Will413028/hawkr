import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const cart = readFileSync(new URL("./CartClient.tsx", import.meta.url), "utf8");
const hook = readFileSync(
	new URL("../../lib/hooks/useCheckoutValidation.ts", import.meta.url),
	"utf8",
);

describe("cart checkout readiness", () => {
	it("requires the validate response to be valid before checkout", () => {
		expect(cart).toMatch(/validation\.valid === true/);
		expect(hook).toMatch(/valid: result\.valid,/);
	});

	it("shows the validation block instead of the retry toast when no delivery temperature is usable", () => {
		expect(cart).toMatch(
			/else if \(validationBlock\) \{\s*emitCartToast\(\{ message: validationBlock/,
		);
		expect(cart).not.toMatch(
			/else if \(deliveryTemp == null\) \{\s*emitCartToast\(\{\s*message: CHECKOUT_NOT_SYNCED/,
		);
		expect(cart).toMatch(/validation\.error \|\| validationBlock/);
	});
});
