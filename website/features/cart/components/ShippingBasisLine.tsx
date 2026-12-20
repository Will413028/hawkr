"use client";

import type { PostalAddress } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import { storeLocation } from "@/lib/seller/store-location";

const ADDRESS_BOOK_HREF = "/account/addresses";

function basisArea(destination: PostalAddress): string {
	const location = storeLocation({
		regionCode: destination.regionCode,
		locality: destination.locality,
	});
	if (location) return `${location.city}${location.district}`;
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
	const area = destination ? basisArea(destination) : undefined;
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
