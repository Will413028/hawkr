import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	ErrorInfoSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	CaseReportSchema,
	CaseSchema,
	CaseState,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";

export const STORE_ID = "100";
export const REPORT_ID = "0190b000-0000-7000-8000-000000000001";
export const CASE_ID = "0190b000-0000-7000-8000-0000000000c1";

export const T0 = new Date("2026-10-18T02:00:00Z");

export function ts(date: Date) {
	return timestampFromDate(date);
}

export function kase(patch: MessageInitShape<typeof CaseSchema> = {}) {
	const init = {
		id: CASE_ID,
		storeId: STORE_ID,
		target: { kind: ReportTargetKind.STORE, id: STORE_ID },
		severity: ViolationSeverity.HIGH,
		state: CaseState.OPEN,
		createTime: ts(T0),
		dueTime: ts(new Date(T0.getTime() + 72 * 3600000)),
		reportCount: BigInt(1),
		etag: "c-1",
		...patch,
	};
	return create(CaseSchema, init as MessageInitShape<typeof CaseSchema>);
}

export function caseReport(
	patch: MessageInitShape<typeof CaseReportSchema> = {},
) {
	const init = {
		id: REPORT_ID,
		reporter: { case: "reporterBuyerId" as const, value: "b-1" },
		createTime: ts(T0),
		submissions: [
			{
				seq: 0,
				category: PolicyCategory.FOOD_SAFETY,
				description: "吃了便當之後腹瀉",
				createTime: ts(T0),
			},
		],
		...patch,
	};
	return create(
		CaseReportSchema,
		init as MessageInitShape<typeof CaseReportSchema>,
	);
}

export function versionConflict(): ConnectError {
	return new ConnectError("etag mismatch", Code.Aborted, undefined, [
		{
			desc: ErrorInfoSchema,
			value: {
				reason: "VERSION_CONFLICT",
				domain: "hawkr",
				metadata: {},
			},
		},
	]);
}

export function withMessage(code: Code, message: string): ConnectError {
	return new ConnectError("raw", code, undefined, [
		{ desc: LocalizedMessageSchema, value: { locale: "zh-TW", message } },
	]);
}
