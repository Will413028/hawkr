"use client";

import {
	ContactKind,
	type Prospect,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/prospect_pb";
import type { KYCStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useState } from "react";
import {
	type GovernanceNotice,
	GovernanceNoticeBanner,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import { StoreReference } from "@/components/reference/Reference";
import { Button, Dialog } from "@/components/UI";
import { kycStatusText } from "@/lib/kyc-status";
import { primaryContactValue } from "@/lib/seller-prospects";
import "@/styles/pages/DelegatedOperations.css";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";

export interface ConvertStoreSummary {
	storeId: string;
	storeName: string;

	storeCode?: string;
	contactPhone?: string;

	certificationCompanyName?: string;
	certificationStatus?: KYCStatus;
}

export function ConvertConfirmDialog({
	prospect,
	store,
	prospectLoading = false,
	prospectLoadFailed = false,
	onRetryProspect,
	submitting,
	notice,
	onConfirm,
	onClose,
}: {
	prospect: Prospect | null;
	store: ConvertStoreSummary;

	prospectLoading?: boolean;

	prospectLoadFailed?: boolean;
	onRetryProspect?: () => void;
	submitting: boolean;
	notice: GovernanceNotice | null;

	onConfirm: () => void;
	onClose: () => void;
}) {
	const [acknowledged, setAcknowledged] = useState(false);

	const descId = "adm-prospect-convert-description";

	const hasStoreContact =
		store.storeCode !== undefined || store.contactPhone !== undefined;

	return (
		<Dialog
			title="確定要將這筆站外業者歸因綁定到這家店嗎？"
			closeLabel="關閉歸因綁定視窗"
			describedBy={descId}
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button
						variant="danger"
						onClick={onConfirm}
						loading={submitting}
						disabled={!acknowledged || !prospect || prospectLoading}
					>
						{submitting ? "送出中…" : "確認歸因綁定"}
					</Button>
				</>
			}
		>
			<p id={descId} className="adm-operation-field-note">
				送出後這筆站外業者會被永久標記為已入駐這家店，沒有反向操作；之後改由
				商家自行維護資料。請仔細核對下方兩側是否真的是同一家業者。
			</p>

			<div className="adm-operation-identity-grid">
				<div className="adm-operation-identity-card">
					<span className="adm-operation-identity-label">
						<MaterialSymbol name="person_search" /> 站外業者（本筆）
					</span>
					{prospect ? (
						<>
							<strong>{prospect.displayName || "（未命名）"}</strong>
							<span>統一編號 · {prospect.taxId || "未填寫"}</span>
							<span>
								信箱 ·{" "}
								{primaryContactValue(prospect.contacts, ContactKind.EMAIL) ||
									"未填寫"}
							</span>
							<span>
								電話 ·{" "}
								{primaryContactValue(prospect.contacts, ContactKind.PHONE) ||
									"未填寫"}
							</span>
						</>
					) : prospectLoadFailed ? (
						<>
							<span>無法讀取業者資料。</span>
							{onRetryProspect ? (
								<Button
									variant="outline"
									size="sm"
									type="button"
									onClick={onRetryProspect}
								>
									重試
								</Button>
							) : null}
						</>
					) : (
						<span aria-live="polite">正在讀取業者資料…</span>
					)}
				</div>
				<div className="adm-operation-identity-card adm-operation-identity-card--target">
					<span className="adm-operation-identity-label">
						<MaterialSymbol name="storefront" /> 選定的商家
					</span>
					<strong>
						<StoreReference
							id={store.storeId}
							name={store.storeName}
							href={null}
						/>
					</strong>

					<span>統一編號 · 此處查無資料（此來源未提供統一編號）</span>
					{hasStoreContact ? (
						<>
							<span>商店代號 · {store.storeCode || "未設定"}</span>
							<span>電話 · {store.contactPhone || "未填寫"}</span>
						</>
					) : (
						<span>此來源未提供聯絡方式資料</span>
					)}
					{store.certificationCompanyName !== undefined && (
						<span>
							認證公司名稱 · {store.certificationCompanyName || "未填寫"}
						</span>
					)}
					{store.certificationStatus !== undefined && (
						<span>認證狀態 · {kycStatusText(store.certificationStatus)}</span>
					)}
				</div>
			</div>

			<label
				htmlFor="adm-convert-ack"
				style={{
					display: "flex",
					alignItems: "flex-start",
					gap: 8,
					marginTop: 16,
					cursor: "pointer",
					fontSize: 14,
					color: "var(--hk-ink)",
				}}
			>
				<input
					id="adm-convert-ack"
					type="checkbox"
					checked={acknowledged}
					onChange={(event) => setAcknowledged(event.target.checked)}
					disabled={submitting}
					style={{
						flex: "0 0 auto",
						width: "auto",
						minWidth: 0,
						margin: "3px 0 0",
						accentColor: "var(--hk-primary-strong)",
					}}
				/>
				<span>
					我已核對上方雙方的名稱／統編／聯絡方式，確認這確實是同一家業者，
					且了解歸因綁定沒有反向操作。
				</span>
			</label>

			<GovernanceNoticeBanner notice={notice} />
		</Dialog>
	);
}
