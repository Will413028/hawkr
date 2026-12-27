"use client";

import {
	createConnectQueryKey,
	useMutation,
	useQuery,
} from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { useQueryClient } from "@tanstack/react-query";
import NotesSection from "@/app/admin/governance/NotesSection";
import { buildCreateCaseNote } from "../../case-actions";

const NOTES_PAGE_SIZE = 100;

function useCaseNotes(caseId: string, pageToken: string) {
	return useQuery(ModerationAdminService.method.listCaseNotes, {
		caseId,
		pageSize: NOTES_PAGE_SIZE,
		pageToken,
	});
}

function useCreateCaseNote(caseId: string) {
	const queryClient = useQueryClient();
	const mutation = useMutation(ModerationAdminService.method.createCaseNote, {
		onSuccess: () =>
			queryClient.invalidateQueries({
				queryKey: createConnectQueryKey({
					schema: ModerationAdminService.method.listCaseNotes,
					cardinality: undefined,
				}),
			}),
	});
	return {
		create: (body: string) =>
			mutation.mutateAsync(buildCreateCaseNote(caseId, body)),
		isPending: mutation.isPending,
	};
}

export function CaseNotesSection({ caseId }: { caseId: string }) {
	return (
		<NotesSection
			titleId="case-notes-title"
			bodyId="case-note-body"
			scopeId={caseId}
			useNotes={useCaseNotes}
			useCreateNote={useCreateCaseNote}
		/>
	);
}
