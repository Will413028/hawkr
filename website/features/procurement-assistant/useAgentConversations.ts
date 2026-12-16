"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { accountQueryFn } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { toast } from "@/lib/feedback/toast";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import {
	type AgentConversationPage,
	type AgentConversationSummary,
	type AgentTranscript,
	deleteAgentConversation,
	fetchAgentConversations,
	fetchAgentTranscript,
	renameAgentConversation,
} from "./conversations";
import { fetchProcurementSnapshot } from "./snapshot";

const EMPTY_PAGE: AgentConversationPage = {
	records: [],
	hasMore: false,
	nextCursorId: null,
	available: false,
};

export function useAgentConversations(enabled = true) {
	const status = useAccountStatus();
	const queryIdentity = useQueryIdentity();
	const queryClient = useQueryClient();
	const defaults = useDefaultErrorText();
	const queryKey = queryKeys.assistant.conversations(queryIdentity);
	const shouldFetch = enabled && status === "signedIn";
	const query = useQuery({
		queryKey,
		enabled,
		placeholderData: EMPTY_PAGE,
		queryFn: accountQueryFn(status, () =>
			fetchAgentConversations({ pageSize: 50 }),
		),
	});
	const page = shouldFetch ? (query.data ?? EMPTY_PAGE) : EMPTY_PAGE;

	const prefetch = async (conversationId: string) => {
		if (!shouldFetch) return;
		const transcript = await queryClient
			.fetchQuery({
				queryKey: queryKeys.assistant.transcript(queryIdentity, conversationId),
				queryFn: () => fetchAgentTranscript(conversationId),
				staleTime: 60_000,
			})
			.catch(() => null as AgentTranscript | null);
		if (!transcript?.requestId) return;
		await queryClient
			.prefetchQuery({
				queryKey: queryKeys.assistant.snapshot(
					queryIdentity,
					transcript.requestId,
				),
				queryFn: () => fetchProcurementSnapshot(transcript.requestId),
				staleTime: 15_000,
			})
			.catch(() => {});
	};

	const invalidate = () =>
		queryClient.invalidateQueries({
			queryKey: queryKeys.assistant.conversations(queryIdentity),
		});

	return {
		prefetch,
		conversations: page.records,
		available: page.available,

		hasMore: page.hasMore,
		loading:
			status === "unknown" ||
			query.isLoading ||
			(query.isFetching && query.isPlaceholderData),
		async rename(conversationId: string, title: string) {
			await queryClient.cancelQueries({ queryKey });
			const previous =
				queryClient.getQueryData<AgentConversationPage>(queryKey);
			queryClient.setQueryData<AgentConversationPage>(queryKey, (old) =>
				old
					? {
							...old,
							records: old.records.map(
								(row): AgentConversationSummary =>
									row.conversationId === conversationId
										? { ...row, title }
										: row,
							),
						}
					: old,
			);
			try {
				await renameAgentConversation(conversationId, title);
			} catch (err) {
				queryClient.setQueryData(queryKey, previous);
				toast.error(errorText(err, defaults));
				return false;
			}
			void invalidate();
			return true;
		},

		async remove(conversationId: string) {
			await queryClient.cancelQueries({ queryKey });
			const previous =
				queryClient.getQueryData<AgentConversationPage>(queryKey);
			queryClient.setQueryData<AgentConversationPage>(queryKey, (old) =>
				old
					? {
							...old,
							records: old.records.filter(
								(row) => row.conversationId !== conversationId,
							),
						}
					: old,
			);
			let settled = false;
			const commit = () => {
				if (settled) return;
				settled = true;
				void (async () => {
					try {
						await deleteAgentConversation(conversationId);
					} catch (err) {
						queryClient.setQueryData(queryKey, previous);
						toast.error(errorText(err, defaults));
						return;
					}
					void invalidate();
				})();
			};
			const undo = () => {
				if (settled) return;
				settled = true;
				queryClient.setQueryData(queryKey, previous);
				void invalidate();
			};
			toast.success("已刪除對話", {
				duration: 6000,
				action: { label: "復原", onClick: undo },
				onAutoClose: commit,
				onDismiss: commit,
			});
			return true;
		},
		refresh: invalidate,
	};
}
