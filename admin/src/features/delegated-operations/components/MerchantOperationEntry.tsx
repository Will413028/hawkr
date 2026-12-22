"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { useQuery } from "@connectrpc/connect-query";
import {
	DelegationAdminService,
	PreflightDenial,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useState } from "react";
import { errorMessage } from "@/lib/error-text";
import { preflightDenialText } from "../labels";
import { buildPreflightRequest } from "../requests";
import OperationPreflightDialog from "./OperationPreflightDialog";

interface MerchantOperationEntryProps {
	storeId: string;

	enabled: boolean;

	blockedReason?: string;

	resolveEligibility?: boolean;
	label?: string;
	compact?: boolean;
}

function loadErrorTitle(error: unknown): string {
	const code = ConnectError.from(error).code;
	if (code === Code.PermissionDenied) return "目前無法開始代行";
	if (
		code === Code.NotFound ||
		code === Code.Unavailable ||
		code === Code.Unimplemented
	) {
		return "代行營運目前未啟用";
	}
	return "無法確認代行權限";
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
	const preflightQuery = useQuery(
		DelegationAdminService.method.preflightDelegation,
		buildPreflightRequest(storeId),
		{
			enabled: enabled && (resolveEligibility || dialogOpen),
			retry: false,
			staleTime: 30_000,
			refetchOnWindowFocus: dialogOpen || resolveEligibility,
		},
	);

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
	const data = preflightQuery.data;
	const denied = data !== undefined && !data.allowed;
	const targetMismatch =
		data !== undefined && data.allowed && data.target?.storeId !== storeId;
	const loadError = targetMismatch
		? {
				title: "目標店家不相符",
				message:
					"伺服器回傳的目標店家與目前選擇不相符，已阻擋建立工作階段。請關閉後重新選擇店家。",
			}
		: denied
			? {
					title: "目前無法開始代行",
					message: preflightDenialText(
						data.denial ?? PreflightDenial.UNSPECIFIED,
					),
				}
			: error
				? {
						title: loadErrorTitle(error),
						message: errorMessage(error),
					}
				: undefined;

	const gateText = denied
		? preflightDenialText(data.denial ?? PreflightDenial.UNSPECIFIED)
		: error && ConnectError.from(error).code === Code.PermissionDenied
			? errorMessage(error)
			: null;

	const eligibilityGateLabel = !resolveEligibility
		? undefined
		: gateText
			? gateText
			: preflightQuery.isLoading
				? "確認代行權限中…"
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
			{dialogOpen && (
				<OperationPreflightDialog
					preflight={
						targetMismatch || denied || data === undefined ? undefined : data
					}
					requestedStoreId={storeId}
					loading={preflightQuery.isLoading || preflightQuery.isFetching}
					loadError={loadError}
					onRetry={() => void preflightQuery.refetch()}
					onClose={() => setDialogOpen(false)}
				/>
			)}
		</div>
	);
}
