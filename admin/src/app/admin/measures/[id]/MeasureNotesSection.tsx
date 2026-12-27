"use client";

import {
	createConnectQueryKey,
	useMutation,
	useQuery,
} from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { useQueryClient } from "@tanstack/react-query";
import NotesSection from "../../governance/NotesSection";
import { buildCreateNote } from "../measure-actions";

const NOTES_PAGE_SIZE = 100;

function useMeasureNotes(measureId: string, pageToken: string) {
	return useQuery(ModerationAdminService.method.listMeasureNotes, {
		measureId,
		pageSize: NOTES_PAGE_SIZE,
		pageToken,
	});
}

function useCreateMeasureNote(measureId: string) {
	const queryClient = useQueryClient();
	const mutation = useMutation(
		ModerationAdminService.method.createMeasureNote,
		{
			onSuccess: () =>
				queryClient.invalidateQueries({
					queryKey: createConnectQueryKey({
						schema: ModerationAdminService.method.listMeasureNotes,
						cardinality: undefined,
					}),
				}),
		},
	);
	return {
		create: (body: string) =>
			mutation.mutateAsync(buildCreateNote(measureId, body)),
		isPending: mutation.isPending,
	};
}

export default function MeasureNotesSection({
	measureId,
}: {
	measureId: string;
}) {
	return (
		<NotesSection
			titleId="measure-notes-title"
			bodyId="measure-note-body"
			scopeId={measureId}
			useNotes={useMeasureNotes}
			useCreateNote={useCreateMeasureNote}
		/>
	);
}
