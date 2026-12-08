"use client";

import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { Drawer } from "@/components/shared/Drawer";
import Button from "@/components/ui/Button";
import { Textarea } from "@/components/ui/Input";
import type { DelegatedMutationMeta } from "@/lib/api/delegated";
import {
	OPERATION_REASON_MAX,
	type SellerMutationRequest,
} from "@/lib/seller-data/scope";

const REASON_MAX = OPERATION_REASON_MAX;

const REASON_PLACEHOLDER_FALLBACK = "例：依賣家來信請求協助調整";

export interface OperationConfirmDrawerProps {
	request: SellerMutationRequest | null;
	submitting?: boolean;
	onCancel: () => void;
	onConfirm: (meta: DelegatedMutationMeta) => void;
}

export default function OperationConfirmDrawer({
	request,
	submitting = false,
	onCancel,
	onConfirm,
}: OperationConfirmDrawerProps) {
	const [reason, setReason] = React.useState("");
	const [notifySeller, setNotifySeller] = React.useState(true);
	const [touched, setTouched] = React.useState(false);

	React.useEffect(() => {
		if (!request) return;
		setReason(request.initialReason ?? "");
		setNotifySeller(request.initialNotifySeller ?? true);
		setTouched(false);
	}, [request]);

	const trimmed = reason.trim();
	const reasonValid = trimmed.length >= 1 && trimmed.length <= REASON_MAX;

	const handleConfirm = () => {
		setTouched(true);
		if (!reasonValid || !request) return;
		onConfirm({
			...(request.expectedVersion === undefined
				? {}
				: { expectedVersion: request.expectedVersion }),
			operationReason: trimmed,
			notifySeller,
		});
	};

	return (
		<Drawer
			open={request !== null}
			onClose={() => {
				if (!submitting) onCancel();
			}}
			side="right"
			className="adm-confirm"
			title={request?.title ?? "檢視變更"}
			isDismissable={!submitting}
			footer={
				<>
					<Button
						type="button"
						variant="bordered"
						className="adm-quiet-button"
						onClick={onCancel}
						disabled={submitting}
					>
						返回修改
					</Button>
					<Button
						type="button"
						color="primary"
						onClick={handleConfirm}
						disabled={submitting || !reasonValid}
						isLoading={submitting}
						loadingLabel="正在寫入代行紀錄"
					>
						{request?.confirmLabel ?? "確認"}
					</Button>
				</>
			}
		>
			{request ? (
				<div className="flex flex-col gap-4">
					<div className="adm-confirm__intent">
						<AppIcon name="shield" size={18} className="shrink-0" />
						<div>
							<strong>{request.intent}</strong>
							{request.hint ? <span>{request.hint}</span> : null}
						</div>
					</div>

					<Textarea
						variant="bordered"
						size="lg"
						label="修改原因"
						isRequired
						value={reason}
						onChange={(e) => setReason(e.target.value.slice(0, REASON_MAX))}
						onBlur={() => setTouched(true)}
						minRows={3}
						placeholder={
							request.reasonPlaceholder ?? REASON_PLACEHOLDER_FALLBACK
						}
						description={`${trimmed.length} / ${REASON_MAX} 字`}
						errorMessage={
							touched && !reasonValid
								? `修改原因為必填，且不得超過 ${REASON_MAX} 字。`
								: undefined
						}
						isInvalid={touched && !reasonValid}
					/>

					{request.changes && request.changes.length > 0 ? (
						<section className="adm-confirm__changes">
							<h3>變更摘要</h3>
							<p>以下為本次修改的重點欄位差異：</p>
							<table>
								<thead>
									<tr>
										<th>欄位</th>
										<th>原始內容</th>
										<th>變更後</th>
									</tr>
								</thead>
								<tbody>
									{request.changes.map((change) => (
										<tr key={change.field}>
											<th scope="row">{change.field}</th>
											<td>{change.before || "—"}</td>
											<td>{change.after || "—"}</td>
										</tr>
									))}
								</tbody>
							</table>
						</section>
					) : null}

					{request.expectedVersion ? (
						<p className="adm-confirm__version">
							<span>目前版本</span>
							<strong>{request.expectedVersion}</strong>
						</p>
					) : request.versionNote ? (
						<p className="adm-confirm__version">
							<span>目前版本</span>
							<strong>{request.versionNote}</strong>
						</p>
					) : null}

					{request.versionedItems && request.versionedItems.length > 0 ? (
						<section className="adm-confirm__versions">
							<h3>目前版本</h3>
							<ul>
								{request.versionedItems.map((item) => (
									<li key={`${item.label}|${item.version}`}>
										<span>{item.label}</span>
										<strong>{item.version}</strong>
									</li>
								))}
							</ul>
						</section>
					) : null}

					<label className="adm-confirm__notify">
						<input
							type="checkbox"
							checked={notifySeller}
							onChange={(e) => setNotifySeller(e.target.checked)}
						/>
						<span>
							<strong>通知賣家</strong>
							<small>完成後將以站內訊息通知賣家。</small>
						</span>
					</label>

					<p className="adm-confirm__audit">
						<AppIcon name="lock" size={15} className="shrink-0" />
						<span>{request.auditNote ?? "將產生不可竄改的代行紀錄"}</span>
					</p>
				</div>
			) : null}
		</Drawer>
	);
}
