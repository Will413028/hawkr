import { Code, ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import type { ShippingFeeSettings } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerAppClient } from "@/lib/connect/seller";

export async function fetchMyShippingFee(): Promise<ShippingFeeSettings | null> {
	try {
		const response = await sellerAppClient().getMyShippingFee({});
		return response.settings!;
	} catch (error) {
		const connectError = ConnectError.from(error);
		const decision = classifyError(factsFromError(connectError));
		if (
			connectError.code === Code.NotFound &&
			decision.action === "reason" &&
			decision.reason === ErrorReason.SHIPPING_FEE_NOT_CONFIGURED
		)
			return null;
		throw error;
	}
}

export async function saveMyShippingFee(
	settings: Pick<
		ShippingFeeSettings,
		"flatFee" | "freeShippingThreshold" | "handlingDays" | "etag"
	>,
): Promise<ShippingFeeSettings> {
	const response = await sellerAppClient().saveMyShippingFee({ settings });
	return response.settings!;
}
