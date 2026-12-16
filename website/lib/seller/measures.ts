import { Code, ConnectError } from "@connectrpc/connect";
import type { DefaultErrorText } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import {
	type Measure,
	MeasureState,
	SellerAppService,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerAppClient } from "@/lib/connect/seller";

export type SellerMeasure = Measure;

type SellerClient = ReturnType<typeof sellerAppClient>;

const MEASURES_PAGE_SIZE = 100;

export async function fetchMyMeasures(
	state: MeasureState = MeasureState.UNSPECIFIED,
	client: () => SellerClient = sellerAppClient,
): Promise<SellerMeasure[]> {
	const measures: SellerMeasure[] = [];
	let pageToken = "";
	do {
		const res = await client().listMyMeasures({
			pageSize: MEASURES_PAGE_SIZE,
			pageToken,
			state,
		});
		measures.push(...res.measures);
		if (res.nextPageToken !== "" && res.nextPageToken === pageToken) {
			throw new Error("ListMyMeasures 的 next_page_token 沒有前進");
		}
		pageToken = res.nextPageToken;
	} while (pageToken !== "");
	return measures;
}

export async function fetchHasMeasures(
	client: () => SellerClient = sellerAppClient,
): Promise<boolean> {
	const res = await client().listMyMeasures({ pageSize: 1 });
	return res.measures.length > 0;
}

export async function fetchMyMeasure(
	measureId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<SellerMeasure> {
	const res = await client().getMyMeasure({ measureId });
	if (!res.measure) throw new Error("GetMyMeasure 的回應沒有措施");
	return res.measure;
}

export interface SubmitAppealInput {
	reason: string;

	evidenceStagedTokens: string[];
}

export async function submitMeasureAppeal(
	measure: Pick<SellerMeasure, "id" | "etag">,
	input: SubmitAppealInput,
	client: () => SellerClient = sellerAppClient,
): Promise<SellerMeasure> {
	const res = await client().submitAppeal({
		measureId: measure.id,
		reason: input.reason,
		evidenceStagedTokens: input.evidenceStagedTokens,
		etag: measure.etag,
	});
	if (!res.measure) throw new Error("SubmitAppeal 的回應沒有措施");
	return res.measure;
}

export async function submitMeasureRemediation(
	measure: Pick<SellerMeasure, "id" | "etag">,
	input: SubmitAppealInput,
	client: () => SellerClient = sellerAppClient,
): Promise<SellerMeasure> {
	const res = await client().requestRemediation({
		measureId: measure.id,
		reason: input.reason,
		evidenceStagedTokens: input.evidenceStagedTokens,
		etag: measure.etag,
	});
	if (!res.measure) throw new Error("RequestRemediation 的回應沒有措施");
	return res.measure;
}

export function appealFailure(e: unknown, defaults: DefaultErrorText) {
	return submitError(e, defaults, SellerAppService.method.submitAppeal);
}

export const REMEDIATION_SUBMITTED_NOTICE = "解除請求已送出，請等候審核";

export function remediationFailure(e: unknown, defaults: DefaultErrorText) {
	return submitError(e, defaults, SellerAppService.method.requestRemediation);
}

export const APPEAL_REASON_MAX_LENGTH = 2000;

export const APPEAL_MAX_EVIDENCE = 5;

export interface AppealFieldErrors {
	reason?: string;

	evidence?: string;

	evidenceByIndex: Record<number, string>;

	other?: string;
}

const EVIDENCE_ITEM_FIELD = /^evidence_staged_tokens\[(\d+)\]/;

export function appealFieldErrors(
	fields: Record<string, string>,
	message?: string,
): AppealFieldErrors {
	const result: AppealFieldErrors = { evidenceByIndex: {} };
	let matched = false;
	for (const [field, text] of Object.entries(fields)) {
		const item = EVIDENCE_ITEM_FIELD.exec(field);
		if (field === "reason") {
			result.reason = text;
			matched = true;
		} else if (field === "evidence_staged_tokens") {
			result.evidence = text;
			matched = true;
		} else if (item) {
			result.evidenceByIndex[Number(item[1])] = text;
			matched = true;
		}
	}
	if (!matched) result.other = message ?? Object.values(fields)[0];
	return result;
}

export const APPEAL_CONFLICT_NOTICE =
	"這項措施已更新，已載入最新內容，請確認後再送出申覆";

export const APPEAL_UNAVAILABLE_NOTICE = "這項措施目前不能提出申覆";
export const APPEAL_RELOAD_FAILED_NOTICE = "無法載入最新版本，請稍後再試。";

export const REMEDIATION_CONFLICT_NOTICE =
	"這項措施已更新，已載入最新內容，請確認後再送出請求";

export const REMEDIATION_UNAVAILABLE_NOTICE = "這項措施目前不能請求解除";

function firstUnavailableMessage(
	unavailabilities: readonly { message?: { message: string } }[],
): string | undefined {
	const text = unavailabilities[0]?.message?.message;
	return text ? text : undefined;
}

export function appealBlockedReason(
	m: Pick<SellerMeasure, "appealUnavailabilities">,
): string | undefined {
	return firstUnavailableMessage(m.appealUnavailabilities);
}

export function appealClosedNotice(
	measure: Pick<SellerMeasure, "appealUnavailabilities">,
): string {
	return appealBlockedReason(measure) ?? APPEAL_UNAVAILABLE_NOTICE;
}

export function remediationBlockedReason(
	m: Pick<SellerMeasure, "remediationUnavailabilities">,
): string | undefined {
	return firstUnavailableMessage(m.remediationUnavailabilities);
}

export function remediationClosedNotice(
	m: Pick<SellerMeasure, "remediationUnavailabilities">,
): string {
	return remediationBlockedReason(m) ?? REMEDIATION_UNAVAILABLE_NOTICE;
}

export type AppealFailureOutcome =
	| { kind: "closed"; latest: SellerMeasure; notice: string }
	| { kind: "refreshed"; latest: SellerMeasure; notice: string }
	| { kind: "fields"; fields: AppealFieldErrors }
	| { kind: "message"; text: string };

interface RequestFailureSpec {
	failure: (
		e: unknown,
		defaults: DefaultErrorText,
	) => ReturnType<typeof appealFailure>;
	canSubmit: (m: SellerMeasure) => boolean;
	conflictNotice: string;
	closedNotice: (m: SellerMeasure) => string;
}

const APPEAL_SPEC: RequestFailureSpec = {
	failure: appealFailure,
	canSubmit: (m) => m.canAppeal,
	conflictNotice: APPEAL_CONFLICT_NOTICE,
	closedNotice: appealClosedNotice,
};

const REMEDIATION_SPEC: RequestFailureSpec = {
	failure: remediationFailure,
	canSubmit: (m) => m.canRequestRemediation,
	conflictNotice: REMEDIATION_CONFLICT_NOTICE,
	closedNotice: remediationClosedNotice,
};

async function settleRequestFailure(
	spec: RequestFailureSpec,
	e: unknown,
	defaults: DefaultErrorText,
	measureId: string,
	reload: (measureId: string) => Promise<SellerMeasure>,
): Promise<AppealFailureOutcome> {
	const failure = spec.failure(e, defaults);
	const failedPrecondition =
		ConnectError.from(e).code === Code.FailedPrecondition;
	if (failure.kind !== "conflict" && !failedPrecondition) {
		if (failure.kind === "fields") {
			return {
				kind: "fields",
				fields: appealFieldErrors(failure.fields, failure.message),
			};
		}
		return { kind: "message", text: failure.message };
	}
	let latest: SellerMeasure;
	try {
		latest = await reload(measureId);
	} catch {
		return { kind: "message", text: APPEAL_RELOAD_FAILED_NOTICE };
	}
	if (spec.canSubmit(latest)) {
		return { kind: "refreshed", latest, notice: spec.conflictNotice };
	}
	return { kind: "closed", latest, notice: spec.closedNotice(latest) };
}

export function settleAppealFailure(
	e: unknown,
	defaults: DefaultErrorText,
	measureId: string,
	reload: (measureId: string) => Promise<SellerMeasure> = fetchMyMeasure,
): Promise<AppealFailureOutcome> {
	return settleRequestFailure(APPEAL_SPEC, e, defaults, measureId, reload);
}

export function settleRemediationFailure(
	e: unknown,
	defaults: DefaultErrorText,
	measureId: string,
	reload: (measureId: string) => Promise<SellerMeasure> = fetchMyMeasure,
): Promise<AppealFailureOutcome> {
	return settleRequestFailure(REMEDIATION_SPEC, e, defaults, measureId, reload);
}
