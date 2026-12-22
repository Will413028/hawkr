"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { enterDelegatedRuntime } from "@/lib/api/delegated-runtime";
import { commitDocumentNavigation } from "@/lib/navigation/document-location";
import {
	clearEndPendingSessionId,
	isEndLatched,
	readEndPendingSessionId,
	writeEndPendingSessionId,
} from "./end-pending-latch";
import {
	canRenderDelegatedWorkspace,
	type DelegatedCapability,
	type DelegatedSessionState,
	type DelegatedSessionSummary,
	delegatedAuditUrl,
	delegatedIdentityKey,
	delegatedIdentityOf,
	resolveDelegatedSessionState,
} from "./session";
import {
	DELEGATED_QUERY_ROOT,
	DELEGATED_SESSION_QUERY_KEY,
	DelegatedSessionError,
	endDelegatedSession,
	fetchDelegatedSessionCurrent,
} from "./session-client";

interface DelegatedSessionContextValue {
	summary: DelegatedSessionSummary | null;
	state: DelegatedSessionState;

	loading: boolean;

	now: number;
	capabilities: DelegatedCapability[];
	hasCapability: (capability: DelegatedCapability) => boolean;
	writesAllowed: boolean;

	registerWriteController: (controller: AbortController) => () => void;
	sessionId: string;
	ending: boolean;
	endError: DelegatedSessionError | Error | null;
	endSession: () => void;

	returnUrl: string;

	auditUrl: string;

	admOrigin: string;
}

export const DelegatedSessionContext =
	React.createContext<DelegatedSessionContextValue | null>(null);

export function useDelegatedSession(): DelegatedSessionContextValue {
	const value = React.useContext(DelegatedSessionContext);
	if (!value) {
		throw new Error("useDelegatedSession 只能在代行工作區（/adm）之下使用");
	}
	return value;
}

export function useOptionalDelegatedSession(): DelegatedSessionContextValue | null {
	return React.useContext(DelegatedSessionContext);
}

export function DelegatedSessionProvider({
	sessionId: pageId,
	admOrigin,
	children,
}: {
	sessionId: string;

	admOrigin: string;
	children: React.ReactNode;
}) {
	const queryClient = useQueryClient();
	const [now, setNow] = React.useState(() => Date.now());
	const [writesBlockedByEnd, setWritesBlockedByEnd] = React.useState(false);
	const [endPendingSessionId, setEndPendingSessionId] = React.useState<
		string | null
	>(null);
	const writeControllersRef = React.useRef(new Set<AbortController>());
	const writableRef = React.useRef(false);
	const previousIdentityRef = React.useRef<string | null>(null);

	const sessionIdRef = React.useRef<string | null>(null);

	React.useEffect(() => {
		setEndPendingSessionId(readEndPendingSessionId());
	}, []);

	React.useEffect(() => enterDelegatedRuntime(), []);

	const currentQuery = useQuery({
		queryKey: DELEGATED_SESSION_QUERY_KEY,
		queryFn: ({ signal }) => fetchDelegatedSessionCurrent(signal),
		retry: false,
		staleTime: 0,
		refetchInterval: 30_000,
		refetchOnWindowFocus: true,
		refetchOnReconnect: true,
	});

	const summary = currentQuery.data ?? null;
	sessionIdRef.current = summary?.sessionId ?? null;
	const pageTargetRef = React.useRef({ pageId: "", storeId: "" });
	if (summary?.sessionId === pageId) {
		pageTargetRef.current = { pageId, storeId: summary.target.storeId };
	}
	const returnUrl =
		pageTargetRef.current.pageId === pageId
			? `${admOrigin}/admin/merchants/${encodeURIComponent(pageTargetRef.current.storeId)}`
			: delegatedAuditUrl(admOrigin, null);

	const state = React.useMemo<DelegatedSessionState>(() => {
		const error = currentQuery.error;
		return resolveDelegatedSessionState({
			summary,
			failed: currentQuery.isError,
			signedOut: error instanceof DelegatedSessionError && error.signedOut,
			expectedSessionId: pageId,
			now,
		});
	}, [currentQuery.error, currentQuery.isError, now, pageId, summary]);

	const endLatched = isEndLatched({
		blockedInMemory: writesBlockedByEnd,
		pendingSessionId: endPendingSessionId,
		currentSessionId: summary?.sessionId ?? null,
	});

	const effectiveState: DelegatedSessionState =
		endLatched && canRenderDelegatedWorkspace(state) ? "end_unknown" : state;

	const abortRegisteredWrites = React.useCallback(() => {
		for (const controller of writeControllersRef.current) controller.abort();
		writeControllersRef.current.clear();
	}, []);

	const purgeDelegatedCache = React.useCallback(async () => {
		await queryClient.cancelQueries({ queryKey: DELEGATED_QUERY_ROOT });
		queryClient.removeQueries({ queryKey: DELEGATED_QUERY_ROOT });
	}, [queryClient]);

	const registerWriteController = React.useCallback(
		(controller: AbortController) => {
			if (!writableRef.current) {
				controller.abort();
				return () => undefined;
			}
			writeControllersRef.current.add(controller);
			return () => {
				writeControllersRef.current.delete(controller);
			};
		},
		[],
	);

	const endMutation = useMutation({
		mutationFn: () => endDelegatedSession(),
		onMutate: async () => {
			setWritesBlockedByEnd(true);
			const sessionId = sessionIdRef.current;
			if (sessionId) {
				writeEndPendingSessionId(sessionId);
				setEndPendingSessionId(sessionId);
			}
			writableRef.current = false;
			abortRegisteredWrites();
			await purgeDelegatedCache();
		},
		onSuccess: async () => {
			clearEndPendingSessionId();
			setEndPendingSessionId(null);
			await purgeDelegatedCache();
			commitDocumentNavigation(returnUrl);
		},
	});

	const writesAllowed =
		canRenderDelegatedWorkspace(effectiveState) &&
		!endLatched &&
		!endMutation.isPending;
	writableRef.current = writesAllowed;

	React.useEffect(() => {
		if (!summary || summary.status !== "active") return;
		const timer = window.setInterval(() => setNow(Date.now()), 1000);
		return () => window.clearInterval(timer);
	}, [summary]);

	const identity = summary
		? delegatedIdentityKey(delegatedIdentityOf(summary))
		: null;
	React.useEffect(() => {
		const previous = previousIdentityRef.current;
		if (previous !== null && identity !== previous) {
			abortRegisteredWrites();
			void purgeDelegatedCache();
		}
		previousIdentityRef.current = identity;
	}, [abortRegisteredWrites, identity, purgeDelegatedCache]);

	React.useEffect(() => {
		if (canRenderDelegatedWorkspace(effectiveState)) return;
		writableRef.current = false;
		abortRegisteredWrites();
		void purgeDelegatedCache();
	}, [abortRegisteredWrites, effectiveState, purgeDelegatedCache]);

	const currentSessionId = summary?.sessionId ?? null;
	React.useEffect(() => {
		if (endPendingSessionId === null || currentSessionId === null) return;
		if (currentSessionId === endPendingSessionId) return;
		clearEndPendingSessionId();
		setEndPendingSessionId(null);
	}, [currentSessionId, endPendingSessionId]);

	const capabilities = summary?.capabilities ?? [];
	const loading = currentQuery.isLoading && !summary;
	const auditUrl = delegatedAuditUrl(admOrigin, summary?.sessionId);
	const value = React.useMemo<DelegatedSessionContextValue>(
		() => ({
			summary,
			state: effectiveState,
			loading,
			now,
			capabilities,
			hasCapability: (capability) => capabilities.includes(capability),
			writesAllowed,
			registerWriteController,
			sessionId: pageId,
			ending: endMutation.isPending,
			endError: endMutation.error,
			endSession: () => endMutation.mutate(),
			returnUrl,
			auditUrl,
			admOrigin,
		}),
		[
			admOrigin,
			auditUrl,
			capabilities,
			effectiveState,
			endMutation.error,
			endMutation.isPending,
			endMutation.mutate,
			loading,
			now,
			pageId,
			registerWriteController,
			returnUrl,
			summary,
			writesAllowed,
		],
	);

	return (
		<DelegatedSessionContext.Provider value={value}>
			{children}
		</DelegatedSessionContext.Provider>
	);
}

export { canRenderDelegatedWorkspace };
