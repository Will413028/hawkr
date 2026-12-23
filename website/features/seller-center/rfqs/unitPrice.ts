import {
	formatMoney,
	type MoneyValue,
	minorToMoney,
	moneyToMinor,
} from "@hawkr/api/proto/money";
import { roundedUnitPrice } from "@/features/procurement-assistant/buyer-quote-contract";

export function unitPriceText(
	goods: MoneyValue | undefined,
	quantity: number,
): string {
	if (!goods) return "";
	const price = roundedUnitPrice(moneyToMinor(goods).toString(), quantity);
	return price
		? formatMoney(minorToMoney(goods.currencyCode, BigInt(price)))
		: "";
}
