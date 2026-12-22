"use client";

import {
	DelegationAdminService,
	type PreflightDelegationResponse,
	type Session,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import type { DelegationReason } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { type FormEvent, useState } from "react";
import { Button, Dialog } from "@/components/UI";
import { READ_CAPABILITIES } from "@/features/delegated-operations/authorization";
import {
	capabilityText,
	DELEGATED_OPERATION_PROHIBITED_LABELS,
	reasonText,
} from "@/features/delegated-operations/labels";
import { errorMessage } from "@/lib/error-text";
import { keepsRequestId, useDelegationClient } from "../client";
import { buildStartDelegationRequest, createRequestId } from "../requests";
import {
	DelegationStartError,
	fetchHandoffUrl,
	type StartFailureCode,
	startSession,
} from "../start";

const START_ERROR_MESSAGES: Record<StartFailureCode, string> = {
	INVALID_DELEGATED_OPERATION_CONTRACT:
		"代行營運回應無法驗證，已停止建立工作階段。",
};

function startErrorText(caught: unknown): string {
	return caught instanceof DelegationStartError
		? START_ERROR_MESSAGES[caught.code]
		: errorMessage(caught);
}

interface OperationPreflightLoadError {
	title: string;
	message: string;
}

const TTL_SHORTCUT_SECONDS = [5 * 60, 10 * 60, 15 * 60] as const;

function ttlOptionsFor(ttlSeconds: number): number[] {
	return [
		...TTL_SHORTCUT_SECONDS.filter((seconds) => seconds < ttlSeconds),
		ttlSeconds,
	];
}

function formatDurationLabel(seconds: number): string {
	return seconds % 60 === 0 ? `${seconds / 60} 分鐘` : `${seconds} 秒`;
}

function safeRequestId(): string {
	return createRequestId() ?? "";
}

interface OperationPreflightDialogProps {
	preflight?: PreflightDelegationResponse;
	requestedStoreId: string;
	loading?: boolean;
	loadError?: OperationPreflightLoadError;
	onRetry?: () => void;
	onClose: () => void;
	onNavigate?: (url: string) => void;
}

export default function OperationPreflightDialog({
	preflight,
	requestedStoreId,
	loading = false,
	loadError,
	onRetry,
	onClose,
	onNavigate,
}: OperationPreflightDialogProps) {
	const client = useDelegationClient();
	const [reason, setReason] = useState<DelegationReason | 0>(0);
	const [caseReference, setCaseReference] = useState("");
	const [chosenTtlSeconds, setChosenTtlSeconds] = useState<number | null>(null);
	const [validationError, setValidationError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const [requestId, setRequestId] = useState(safeRequestId);
	const renewRequestId = () => setRequestId(safeRequestId());
	const navigate = onNavigate ?? ((url: string) => window.location.assign(url));
	const [startedSession, setStartedSession] = useState<Session | null>(null);

	const ttlOptions = preflight ? ttlOptionsFor(preflight.ttlSeconds) : [];
	const ttlSeconds =
		chosenTtlSeconds !== null && ttlOptions.includes(chosenTtlSeconds)
			? chosenTtlSeconds
			: (preflight?.ttlSeconds ?? 0);
	const selectedReason = preflight?.reasonOptions.find(
		(option) => option.reason === reason,
	);
	const caseRequired = selectedReason?.caseReferenceRequired === true;
	const readCapabilities =
		preflight?.capabilities.filter((capability) =>
			READ_CAPABILITIES.has(capability),
		) ?? [];
	const writeCapabilities =
		preflight?.capabilities.filter(
			(capability) => !READ_CAPABILITIES.has(capability),
		) ?? [];
	const waitingForPreflight = loading || (!preflight && !loadError);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		setValidationError(null);
		if (!preflight || preflight.target?.storeId !== requestedStoreId) {
			setValidationError(
				"尚未取得與目前店家相符的代行權限，已阻擋建立工作階段。",
			);
			return;
		}
		if (!reason) {
			setValidationError("請選擇代行原因。");
			return;
		}
		if (caseRequired && !caseReference.trim()) {
			setValidationError("請填寫可追溯的案件編號或工單編號。");
			return;
		}
		if (!requestId) {
			setValidationError(
				"瀏覽器無法建立安全的操作識別碼，請更新瀏覽器後再試。",
			);
			return;
		}
		setSubmitting(true);
		let created = false;
		try {
			let session = startedSession;
			created = session !== null;
			if (!session) {
				const request = buildStartDelegationRequest({
					requestId,
					storeId: preflight.target.storeId,
					reason,
					caseReference: caseReference.trim(),
					capabilities: preflight.capabilities,
					ttlSeconds,
				});
				try {
					session = await startSession(client, request);
				} catch (caught) {
					if (
						!keepsRequestId(
							caught,
							DelegationAdminService.method.startDelegation,
							request,
						)
					) {
						renewRequestId();
					}
					throw caught;
				}
				setStartedSession(session);
			}
			created = true;
			navigate(await fetchHandoffUrl(client, session.id));
		} catch (caught) {
			setValidationError(
				created
					? `工作階段已建立，但無法進入工作區，請按「建立工作階段」重試：${startErrorText(caught)}`
					: startErrorText(caught),
			);
			setSubmitting(false);
		}
	};

	const displayError = validationError;

	return (
		<Dialog
			variant="operation"
			size="preflight"
			title="開始代行營運"
			titleIcon="shield_lock"
			description="你仍會以 ADM 身分操作；目標店家、原因、核發範圍與每次變更都會留下稽核紀錄。"
			closeLabel="關閉開始代行營運視窗"
			onClose={onClose}
			busy={submitting}
			ariaBusy={waitingForPreflight || submitting}
			form={preflight ? { onSubmit: handleSubmit } : undefined}
			footerClassName={
				preflight ? "adm-operation-dialog-actions--preflight" : undefined
			}
			footer={
				preflight ? (
					<>
						<span>
							<MaterialSymbol name="policy" />
							建立後，工作列會持續顯示 ADM、店家與剩餘時間
						</span>
						<div>
							<Button
								variant="ghost"
								type="button"
								onClick={onClose}
								disabled={submitting}
							>
								取消
							</Button>
							<Button type="submit" loading={submitting}>
								{submitting ? "正在前往代行工作區" : "建立工作階段"}
							</Button>
						</div>
					</>
				) : (
					<>
						<Button variant="ghost" type="button" onClick={onClose}>
							關閉
						</Button>
						{!waitingForPreflight && onRetry && (
							<Button variant="outline" type="button" onClick={onRetry}>
								重新確認資格
							</Button>
						)}
					</>
				)
			}
		>
			{preflight ? (
				<>
					<div className="adm-operation-identity-grid">
						<div className="adm-operation-identity-card adm-operation-identity-card--target">
							<span className="adm-operation-identity-label">
								<MaterialSymbol name="storefront" />
								代行目標
							</span>
							<strong>{preflight.target?.storeName}</strong>
							<span>Store ID · {preflight.target?.storeId}</span>
							<span>Account ID · {preflight.target?.sellerAccountId}</span>
						</div>
						<div className="adm-operation-identity-card">
							<span className="adm-operation-identity-label">
								<MaterialSymbol name="admin_panel_settings" />
								實際操作者
							</span>
							<strong>{preflight.actor?.displayName}</strong>
							<span>ADM Admin ID · {preflight.actor?.adminId}</span>
							<em>不會切換成賣家登入身分</em>
						</div>
					</div>

					<fieldset className="adm-operation-reasons">
						<legend>這次為什麼需要代行？（必選）</legend>
						<p>請選擇伺服器核准的原因；原因會和後續操作一起寫入稽核紀錄。</p>
						<div className="adm-operation-reason-grid">
							{preflight.reasonOptions.map((option) => (
								<label
									className={`adm-operation-reason-card${reason === option.reason ? " is-selected" : ""}`}
									key={option.reason}
								>
									<input
										type="radio"
										name="reasonCode"
										value={option.reason}
										checked={reason === option.reason}
										onChange={() => {
											setReason(option.reason);
											renewRequestId();
											setValidationError(null);
										}}
										required
									/>
									<span>
										<strong>{reasonText(option.reason)}</strong>
										<small>
											{option.caseReferenceRequired
												? "需綁定案件或工單編號"
												: "案件編號可選填"}
										</small>
									</span>
								</label>
							))}
						</div>
					</fieldset>

					<div className="adm-operation-field adm-operation-field--wide">
						<label htmlFor="adm-operation-case">
							案件或工單編號
							{selectedReason ? (caseRequired ? "（必填）" : "（選填）") : ""}
						</label>
						<input
							id="adm-operation-case"
							name="caseReference"
							type="text"
							value={caseReference}
							onChange={(event) => {
								setCaseReference(event.target.value);
								renewRequestId();
								setValidationError(null);
							}}
							placeholder="例如 CS-20260806-001"
							maxLength={200}
							required={caseRequired}
							autoComplete="off"
						/>
						<span className="adm-operation-field-note">
							請填可追溯的客服、招商或營運工單；不要填密碼、身分證或付款資料。
						</span>
					</div>

					<div className="adm-operation-field">
						<label htmlFor="adm-operation-ttl">代行工作階段時長</label>
						<select
							id="adm-operation-ttl"
							name="ttlSeconds"
							value={String(ttlSeconds)}
							onChange={(event) => {
								setChosenTtlSeconds(Number(event.target.value));
								renewRequestId();
								setValidationError(null);
							}}
						>
							{ttlOptions.map((seconds) => (
								<option key={seconds} value={String(seconds)}>
									{formatDurationLabel(seconds)}
								</option>
							))}
						</select>
						<span className="adm-operation-field-note">
							只能選擇不長於伺服器核發的窗口；閒置{" "}
							{formatDurationLabel(preflight.idleSeconds)}
							後自動結束。
						</span>
					</div>

					<section
						className="adm-operation-section"
						aria-labelledby="scope-title"
					>
						<div className="adm-operation-section-heading">
							<div>
								<h3 id="scope-title">伺服器核發的操作範圍</h3>
								<p>範圍只供確認，無法在瀏覽器新增權限。</p>
							</div>
							<span className="adm-operation-ttl">
								<MaterialSymbol name="schedule" />
								最長 {formatDurationLabel(ttlSeconds)}
							</span>
						</div>
						<div className="adm-operation-scope-groups">
							<div className="adm-operation-scope-group">
								<strong>
									<MaterialSymbol name="visibility" />
									可查看
								</strong>
								<div className="adm-operation-scope-list">
									{readCapabilities.map((capability) => (
										<span className="adm-operation-scope" key={capability}>
											{capabilityText(capability)}
										</span>
									))}
								</div>
							</div>
							<div className="adm-operation-scope-group adm-operation-scope-group--write">
								<strong>
									<MaterialSymbol name="edit" />
									可變更
								</strong>
								{writeCapabilities.length > 0 ? (
									<div className="adm-operation-scope-list">
										{writeCapabilities.map((capability) => (
											<span className="adm-operation-scope" key={capability}>
												{capabilityText(capability)}
											</span>
										))}
									</div>
								) : (
									<span className="adm-operation-scope-empty">
										此工作階段沒有內容寫入權限
									</span>
								)}
							</div>
						</div>
					</section>

					<div className="adm-operation-boundary">
						<div className="adm-operation-boundary-heading">
							<MaterialSymbol name="lock_person" />
							<div>
								<strong>賣家專屬，永遠不會核發</strong>
								<span>直接呼叫 API 也會被拒絕</span>
							</div>
						</div>
						<ul>
							{DELEGATED_OPERATION_PROHIBITED_LABELS.map((label) => (
								<li key={label}>{label}</li>
							))}
						</ul>
					</div>

					{displayError && (
						<div className="adm-operation-error" role="alert">
							<MaterialSymbol name="error" />
							<div>{displayError}</div>
						</div>
					)}
				</>
			) : waitingForPreflight ? (
				<div className="adm-operation-preflight-loading" role="status">
					<MaterialSymbol name="progress_activity" />
					<div>
						<strong>正在向伺服器確認代行權限</strong>
						<span>瀏覽器不會自行決定權限或工作階段時間。</span>
					</div>
				</div>
			) : (
				<div className="adm-operation-preflight-blocked" role="alert">
					<MaterialSymbol name="gpp_bad" />
					<div>
						<strong>{loadError?.title ?? "目前無法開始代行"}</strong>
						<p>
							{loadError?.message ??
								"伺服器尚未證明目前店家可被代行，已維持封鎖。"}
						</p>
					</div>
				</div>
			)}
		</Dialog>
	);
}
