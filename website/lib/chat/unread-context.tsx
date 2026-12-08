"use client";

import * as React from "react";
import { useAuth } from "@/lib/auth/context";
import { fetchUnreadCount } from "@/lib/chat/repo";
import {
	type UnreadPollingResult,
	useChatUnreadStream,
} from "@/lib/chat/useChatUnreadStream";
import { chatSideOf } from "@/lib/chat/workspace";

const ChatUnreadContext = React.createContext<UnreadPollingResult | null>(null);

export function ChatUnreadProvider({
	children,
}: {
	children: React.ReactNode;
}) {
	const { activeRole, status } = useAuth();
	const side = chatSideOf(activeRole);
	const fetcher = React.useCallback(() => fetchUnreadCount(side), [side]);
	const value = useChatUnreadStream({
		fetcher,
		enabled: status === "signedIn",
		resetSignal: activeRole,
		side,
	});

	return (
		<ChatUnreadContext.Provider value={value}>
			{children}
		</ChatUnreadContext.Provider>
	);
}

export function useChatUnread(): UnreadPollingResult {
	const ctx = React.useContext(ChatUnreadContext);
	if (ctx) return ctx;
	return {
		count: 0,
		loading: false,
		refresh: async () => {},
		setCount: () => {},
		decrement: () => {},
		increment: () => {},
	};
}
