import { currencyDecimals } from "@hawkr/api/proto/money";
import { minimumReturnRefundMinor } from "./after-sale";

export function parseAmountMinor(
	text: string,
	currency: string,
): bigint | undefined {
	const decimals = currencyDecimals(currency);
	const match = /^(\d+)(?:\.(\d+))?$/.exec(text.trim());
	if (!match) return undefined;
	const fraction = match[2] ?? "";
	if (fraction.length > decimals) return undefined;
	return BigInt(`${match[1]}${fraction.padEnd(decimals, "0")}`);
}

export interface ShortRefundInput {
	amount: bigint | undefined;
	refundable: bigint;
	reason: string;
	photoCount: number;
}

export interface ShortRefundProblems {
	amount?: "invalid" | "exceeds" | "tooLow";
	reason?: "required";
	photos?: "required";
}

export function shortRefundProblems({
	amount,
	refundable,
	reason,
	photoCount,
}: ShortRefundInput): ShortRefundProblems {
	if (amount === undefined) return { amount: "invalid" };
	if (amount > refundable) return { amount: "exceeds" };
	if (amount < minimumReturnRefundMinor(refundable))
		return { amount: "tooLow" };
	if (amount === refundable) return {};
	const problems: ShortRefundProblems = {};
	if (reason.trim() === "") problems.reason = "required";
	if (photoCount === 0) problems.photos = "required";
	return problems;
}

export interface SellerRefundProblems {
	amount?: "invalid" | "exceeds";
	reason?: "required";
}

export function sellerRefundProblems({
	amount,
	refundable,
	reason,
}: Omit<ShortRefundInput, "photoCount">): SellerRefundProblems {
	const problems: SellerRefundProblems = {};
	if (amount === undefined || amount <= BigInt(0)) problems.amount = "invalid";
	else if (amount > refundable) problems.amount = "exceeds";
	if (reason.trim() === "") problems.reason = "required";
	return problems;
}
