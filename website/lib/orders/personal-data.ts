import { ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";

export function isPersonalDataCleared(error: unknown): boolean {
	return (
		classifyError(factsFromError(ConnectError.from(error))).reason ===
		ErrorReason.ORDER_PERSONAL_DATA_CLEARED
	);
}
