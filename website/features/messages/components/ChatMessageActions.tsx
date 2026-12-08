"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import ReportActionMenu from "@/features/report/ReportActionMenu";
import { blockPeerByMessage } from "@/lib/chat/block";
import type { ChatSide } from "@/lib/chat/types";

export default function ChatMessageActions({
	side,
	messageId,
	peerName,
	onBlocked,
}: {
	side: ChatSide;
	messageId: string;
	peerName: string;
	onBlocked?: () => void;
}) {
	const tReport = useTranslations("report");
	const tSeller = useTranslations("seller.comments");
	const block = React.useMemo(
		() => ({
			name: peerName,
			description:
				side === "store"
					? tSeller("blockDescription")
					: tReport("blockStoreDescription"),
			run: () => blockPeerByMessage(side, messageId),
			onBlocked,
		}),
		[side, messageId, peerName, onBlocked, tReport, tSeller],
	);
	return (
		<span className="absolute left-full top-1/2 ml-1 -translate-y-1/2">
			<ReportActionMenu
				target={{ kind: "chatMessage", id: messageId }}
				block={block}
			/>
		</span>
	);
}
