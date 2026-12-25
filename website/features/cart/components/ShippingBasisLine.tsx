"use client";

import type { PostalAddress } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import { formatArea, hasRegionDataset } from "@hawkr/twaddr/postal-address";
import { useLocale, useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import { storeLocation } from "@/lib/seller/store-location";

const ADDRESS_BOOK_HREF = "/account/addresses";

function basisArea(destination: PostalAddress, locale: string): string {
	const location = storeLocation({
		regionCode: destination.regionCode,
		locality: destination.locality,
	});
	if (location) return `${location.city}${location.district}`;
	if (!hasRegionDataset(destination.regionCode)) {
		return formatArea(destination, locale);
	}
	return [
		destination.regionCode,
		destination.administrativeArea,
		destination.locality,
	]
		.filter(Boolean)
		.join(" ");
}

export function ShippingBasisLine({
	destination,
}: {
	destination: PostalAddress | undefined;
}) {
	const t = useTranslations("cartShippingPreview");
	const locale = useLocale();
	const area = destination ? basisArea(destination, locale) : undefined;
	return (
		<p
			className="cart-type-support text-hk-body m-0"
			data-shipping-basis={area ? "address" : "missing"}
		>
			{area ? t("basis", { area }) : t("missing")}{" "}
			<Link href={ADDRESS_BOOK_HREF} className="text-hk-primary underline">
				{area ? t("change") : t("add")}
			</Link>
		</p>
	);
}
