"use client";

import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { ContactRevealReason } from "@hawkr/api/gen/hawkr/admin/common/v1alpha1/contact_reveal_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import {
	type RevealStoreContactResponse,
	SellerAdminService,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { adminCommonContactRevealReason } from "@hawkr/ui-text/keys";
import RevealDialog from "@/components/UI/RevealDialog";
import { staffTextOrUnknown } from "@/lib/ui-text";

const REASONS = [
	ContactRevealReason.USER_SUPPORT,
	ContactRevealReason.REVIEW_FOLLOW_UP,
	ContactRevealReason.BUYER_COMPLAINT,
	ContactRevealReason.LEGAL_REQUEST,
	ContactRevealReason.RISK_INVESTIGATION,
];

function reasonOptions() {
	return REASONS.map((value) => ({
		value,
		label: staffTextOrUnknown(adminCommonContactRevealReason(value)),
	}));
}

export function RevealStoreContactDialog({
	storeId,
	onClose,
	onRevealed,
}: {
	storeId: string;
	onClose: () => void;
	onRevealed: (revealed: RevealStoreContactResponse) => void;
}) {
	const transport = useTransport();
	return (
		<RevealDialog
			idPrefix="store-reveal"
			title="查看完整聯絡資料"
			reasons={reasonOptions()}
			onClose={onClose}
			onReveal={async (reason, caseReference) => {
				onRevealed(
					await createClient(SellerAdminService, transport).revealStoreContact({
						id: storeId,
						reason,
						caseReference,
					}),
				);
			}}
		/>
	);
}

export function RevealAccountEmailDialog({
	accountId,
	onClose,
	onRevealed,
}: {
	accountId: string;
	onClose: () => void;
	onRevealed: (email: string) => void;
}) {
	const transport = useTransport();
	return (
		<RevealDialog
			idPrefix="account-reveal"
			title="查看完整登入信箱"
			reasons={reasonOptions()}
			onClose={onClose}
			onReveal={async (reason, caseReference) => {
				const res = await createClient(
					IdentityAdminService,
					transport,
				).revealAccountEmail({ accountId, reason, caseReference });
				onRevealed(res.email);
			}}
		/>
	);
}
