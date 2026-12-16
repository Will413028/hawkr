"use client";

import { create } from "zustand";
import { devtools } from "zustand/middleware";

interface ChatDrawerState {
	targetId: string | null;

	peerName?: string;
	peerAvatar?: string;
	openChat: (
		targetId: string | number,
		hints?: { name?: string; avatar?: string },
	) => void;
	closeChat: () => void;
}

export const useChatDrawerStore = create<ChatDrawerState>()(
	devtools(
		(set) => ({
			targetId: null,
			peerName: undefined,
			peerAvatar: undefined,
			openChat: (targetId, hints) =>
				set(
					{
						targetId: String(targetId),
						peerName: hints?.name || undefined,
						peerAvatar: hints?.avatar || undefined,
					},
					false,
					"chat-drawer/open",
				),
			closeChat: () =>
				set(
					{ targetId: null, peerName: undefined, peerAvatar: undefined },
					false,
					"chat-drawer/close",
				),
		}),
		{
			name: "chat-drawer-store",
			enabled: process.env.NODE_ENV === "development",
		},
	),
);
