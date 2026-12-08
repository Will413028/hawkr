"use client";

import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useQuery } from "@tanstack/react-query";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { delegationAuthorizationErrorMessage } from "@/features/delegated-operations/authorization";
import {
	DelegatedOperationClientError,
	getDelegatedOperationPreflight,
} from "@/services/delegated-operations";
import OperationPreflightDialog from "./OperationPreflightDialog";

const START_ERROR_MESSAGES: Record<string, string> = {
	DELEGATED_OPERATION_UNAVAILABLE: "此環境尚未啟用代行營運服務。",
	DELEGATED_OPERATION_DENIED: "此店家目前不可建立代行工作階段。",
	DELEGATED_OPERATION_REASON_DENIED:
		"代行原因不在目前核准範圍內，請重新確認資格後選擇。",
	CASE_REFERENCE_REQUIRED: "此代行原因需要可追溯的案件編號。",
	INVALID_DELEGATED_OPERATION_CONTRACT:
		"代行營運回應無法驗證，已停止建立工作階段。",
	DELEGATED_OPERATION_ALREADY_REDEEMED:
		"這份代行申請已進入工作區，無法再次使用同一份申請。請先結束現有工作階段。",
	DELEGATED_OPERATION_RECONCILIATION_FAILED:
		"無法確認剛建立的代行工作階段，請直接重試（會沿用同一份申請）。",
	DELEGATED_OPERATION_RECONCILIATION_MISMATCH:
		"剛建立的代行工作階段無法安全核對，已停止進入工作區。",
	WEB_ORIGIN_NOT_CONFIGURED:
		"這個環境沒有設定代行工作區位址，請聯絡維運人員確認 WEB_ORIGIN。",
	UPSTREAM_TIMEOUT: "建立代行營運工作階段逾時，請直接重試。",
	UPSTREAM_UNREACHABLE: "無法連線至代行營運服務。",
	UPSTREAM_FAILURE: "代行營運服務暫時無法使用，請稍後再試。",
};

function startErrorMessage(code: string): string {
	const fallback = `代行營運服務拒絕了這次申請（代碼 ${code}）。`;
	const known = START_ERROR_MESSAGES[code];
	if (known) return known;
	if (/^\d+$/u.test(code)) {
		return delegationAuthorizationErrorMessage(Number(code), fallback);
	}
	return fallback;
}

interface MerchantOperationEntryProps {
	storeId: string;

	enabled: boolean;

	blockedReason?: string;

	resolveEligibility?: boolean;
	label?: string;
	compact?: boolean;
}

export default function MerchantOperationEntry({
	storeId,
	enabled,
	blockedReason,
	resolveEligibility = false,
	label = "開始代行營運",
	compact = false,
}: MerchantOperationEntryProps) {
	const [dialogOpen, setDialogOpen] = useState(false);
	const searchParams = useSearchParams();
	const startErrorCode =
		searchParams.get("delegation_store") === storeId
			? searchParams.get("delegation_error")
			: null;
	const resumedIdempotencyKey = startErrorCode
		? (searchParams.get("delegation_key") ?? undefined)
		: undefined;
	const startErrorTraceId = startErrorCode
		? searchParams.get("delegation_trace")
		: null;
	const startDenied = startErrorCode === "DELEGATED_OPERATION_DENIED";
	const preflightQuery = useQuery({
		queryKey: ["delegated-operation", "preflight", storeId],
		queryFn: () => getDelegatedOperationPreflight(storeId),
		enabled: enabled && (resolveEligibility || dialogOpen || startDenied),
		retry: false,
		staleTime: 30_000,
		refetchOnWindowFocus: dialogOpen || resolveEligibility,
	});

	if (!enabled) return null;

	if (blockedReason) {
		return (
			<div className="adm-operation-entry">
				<button
					type="button"
					className={`adm-operation-trigger${compact ? " adm-operation-trigger--compact" : ""}`}
					disabled
				>
					{blockedReason}
				</button>
			</div>
		);
	}

	const error = preflightQuery.error;
	const targetMismatch =
		preflightQuery.data !== undefined &&
		preflightQuery.data.target.storeId !== storeId;
	const loadError = targetMismatch
		? {
				title: "目標店家不相符",
				message:
					"伺服器回傳的目標店家與目前選擇不相符，已阻擋建立工作階段。請關閉後重新選擇店家。",
			}
		: error
			? {
					title:
						error instanceof DelegatedOperationClientError &&
						error.status === 403
							? "目前無法開始代行"
							: error instanceof DelegatedOperationClientError &&
									(error.status === 404 || error.status === 503)
								? "代行營運目前未啟用"
								: "無法確認代行資格",
					message:
						error instanceof Error
							? error.message
							: "目前無法確認代行資格，請稍後再試。",
					traceId:
						error instanceof DelegatedOperationClientError
							? error.traceId
							: undefined,
					deniedCode:
						error instanceof DelegatedOperationClientError
							? error.deniedCode
							: undefined,
				}
			: undefined;

	const preflightDenial =
		error instanceof DelegatedOperationClientError && error.status === 403
			? error
			: null;

	const currentDenial = startDenied ? preflightDenial : null;

	const eligibilityGateLabel = !resolveEligibility
		? undefined
		: preflightDenial
			? preflightDenial.message
			: preflightQuery.isLoading
				? "確認代行資格中…"
				: undefined;

	return (
		<div className="adm-operation-entry">
			{eligibilityGateLabel ? (
				<button
					type="button"
					className={`adm-operation-trigger${compact ? " adm-operation-trigger--compact" : ""}`}
					disabled
				>
					{eligibilityGateLabel}
				</button>
			) : (
				<button
					type="button"
					className={`adm-operation-trigger${compact ? " adm-operation-trigger--compact" : ""}`}
					onClick={() => setDialogOpen(true)}
					aria-haspopup="dialog"
					aria-expanded={dialogOpen}
					aria-label={`${label}（需再次確認資格與範圍）`}
				>
					<MaterialSymbol name="manage_accounts" />
					{label}
				</button>
			)}
			{startErrorCode && (
				<div className="adm-operation-error" role="alert">
					<MaterialSymbol name="error" />
					<div>
						{currentDenial
							? currentDenial.message
							: startErrorMessage(startErrorCode)}
						{currentDenial?.deniedCode ? (
							<span className="adm-operation-trace">
								原因代碼：{currentDenial.deniedCode}
							</span>
						) : null}
						{startErrorTraceId && (
							<span className="adm-operation-trace">
								追蹤編號：{startErrorTraceId}
							</span>
						)}
					</div>
				</div>
			)}
			{dialogOpen && (
				<OperationPreflightDialog
					preflight={targetMismatch ? undefined : preflightQuery.data}
					requestedStoreId={storeId}
					loading={preflightQuery.isLoading || preflightQuery.isFetching}
					loadError={loadError}
					resumedIdempotencyKey={resumedIdempotencyKey}
					onRetry={() => void preflightQuery.refetch()}
					onClose={() => setDialogOpen(false)}
				/>
			)}
		</div>
	);
}
