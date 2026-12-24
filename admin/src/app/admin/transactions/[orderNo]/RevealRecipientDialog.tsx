"use client";

import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import {
	OrderingAdminService,
	RecipientRevealReason,
	type RevealRecipientContactResponse,
} from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import { adminOrderingRecipientRevealReason } from "@hawkr/ui-text/keys";
import RevealDialog from "@/components/UI/RevealDialog";
import { staffTextOrUnknown } from "@/lib/ui-text";

const REASONS = [
	RecipientRevealReason.BUYER_COMPLAINT,
	RecipientRevealReason.DELIVERY_DISPUTE,
	RecipientRevealReason.LEGAL_REQUEST,
	RecipientRevealReason.RISK_INVESTIGATION,
];

export function recipientRevealReasons() {
	return REASONS.map((value) => ({
		value,
		label: staffTextOrUnknown(adminOrderingRecipientRevealReason(value)),
	}));
}

export default function RevealRecipientDialog({
	orderNo,
	onClose,
	onRevealed,
	onError,
}: {
	orderNo: string;
	onClose: () => void;
	onRevealed: (revealed: RevealRecipientContactResponse) => void;
	onError: (error: unknown) => void;
}) {
	const transport = useTransport();
	return (
		<RevealDialog
			idPrefix="order-reveal"
			title="查看完整收件資料"
			reasons={recipientRevealReasons()}
			onClose={onClose}
			onReveal={async (reason, caseReference) => {
				try {
					onRevealed(
						await createClient(
							OrderingAdminService,
							transport,
						).revealRecipientContact({ orderNo, reason, caseReference }),
					);
				} catch (error) {
					onError(error);
					throw error;
				}
			}}
		/>
	);
}
