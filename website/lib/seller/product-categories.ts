import { messagesFor } from "@/lib/intl/config";
import { defaultLocale } from "@/lib/intl/locales";

export const PRODUCT_CATEGORY_IDS = [
	"apparel",
	"home",
	"stationery",
	"beauty",
	"electronics",
	"food",
	"other",
] as const;

const labels = messagesFor(defaultLocale).content.productCategories;

export const PRODUCT_CATEGORY_VALUES: readonly string[] =
	PRODUCT_CATEGORY_IDS.map((id) => labels[id]);
