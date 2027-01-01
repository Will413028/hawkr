import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	BuyerReference,
	StoreReference,
} from "@/components/reference/Reference";

export function MeasureSubject({
	measure,
	href,
}: {
	measure: Pick<Measure, "storeName" | "storeId" | "buyerId">;
	href?: string;
}) {
	if (measure.buyerId)
		return (
			<>
				買家 <BuyerReference id={measure.buyerId} href={href} />
			</>
		);
	return (
		<StoreReference id={measure.storeId} name={measure.storeName} href={href} />
	);
}
