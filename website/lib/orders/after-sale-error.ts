import { ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { isResultUnknown } from "@/lib/connect/result-unknown";

export type AfterSaleFailure =
	| { kind: "unknown" }
	| { kind: "changed" }
	| { kind: "alreadyOpen" }
	| { kind: "notAllowed" }
	| { kind: "tooEarly"; reportableAt: Date | undefined }
	| { kind: "fields"; fields: Record<string, string> }
	| { kind: "other" };

export function afterSaleFailure(error: unknown): AfterSaleFailure {
	if (isResultUnknown(error)) return { kind: "unknown" };
	const decision = classifyError(factsFromError(ConnectError.from(error)));
	switch (decision.reason) {
		case ErrorReason.AFTER_SALE_STATUS_INVALID:
		case ErrorReason.ORDER_STATUS_INVALID:
			return { kind: "changed" };
		case ErrorReason.AFTER_SALE_ALREADY_OPEN:
			return { kind: "alreadyOpen" };
		case ErrorReason.AFTER_SALE_NOT_ALLOWED:
			return { kind: "notAllowed" };
		case ErrorReason.NOT_RECEIVED_TOO_EARLY: {
			const at = Date.parse(decision.metadata?.reportableAt ?? "");
			return {
				kind: "tooEarly",
				reportableAt: Number.isNaN(at) ? undefined : new Date(at),
			};
		}
	}
	return decision.action === "fields"
		? {
				kind: "fields",
				fields: Object.fromEntries(
					(decision.fields ?? []).map((f) => [f.field, f.message ?? ""]),
				),
			}
		: { kind: "other" };
}
