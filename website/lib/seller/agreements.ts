import { Code, ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { AgreementKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { SELLER_AGREEMENTS } from "@/features/legal/documents/sellerAgreements.gen";

export interface AgreementAcceptanceInput {
	kind: AgreementKind;
	version: string;
}

export const AGREEMENT_OUTDATED_NOTICE = "條款已更新，請重新整理頁面後再勾選。";

type AgreementName = keyof typeof SELLER_AGREEMENTS;

function agreementOf(kind: AgreementKind): {
	version: string;
	url: string;
} {
	const name = AgreementKind[kind] as AgreementName | undefined;
	const found = name === undefined ? undefined : SELLER_AGREEMENTS[name];
	if (!found) throw new Error(`沒有 ${kind} 的條款版本`);
	return found;
}

export function agreementUrl(kind: AgreementKind): string {
	return agreementOf(kind).url;
}

export function acceptancesOf(
	kinds: readonly AgreementKind[],
): AgreementAcceptanceInput[] {
	return kinds.map((kind) => ({ kind, version: agreementOf(kind).version }));
}

export function isAgreementOutdated(error: unknown): boolean {
	const e = ConnectError.from(error);
	if (e.code !== Code.FailedPrecondition) return false;
	const d = classifyError(factsFromError(e));
	return d.action === "reason" && d.reason === ErrorReason.AGREEMENT_OUTDATED;
}
