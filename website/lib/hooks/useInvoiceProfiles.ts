"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import {
	createInvoiceProfile,
	deleteInvoiceProfile,
	fetchInvoiceProfiles,
	setDefaultInvoiceProfile,
	updateInvoiceProfile,
} from "@/lib/invoices/buyer-repo";
import type {
	CreateInvoiceProfileInput,
	InvoiceProfile,
	UpdateInvoiceProfileInput,
} from "@/lib/invoices/types";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseInvoiceProfilesResult {
	profiles: InvoiceProfile[];
	defaultProfile: InvoiceProfile | null;
	loading: boolean;

	error: string | null;
	refresh: () => Promise<void>;
	create: (
		input: CreateInvoiceProfileInput,
		idempotencyKey: string,
	) => Promise<InvoiceProfile>;
	update: (
		profileId: string,
		input: UpdateInvoiceProfileInput,
		idempotencyKey: string,
	) => Promise<InvoiceProfile>;
	remove: (profileId: string, idempotencyKey: string) => Promise<boolean>;
	setDefault: (
		profileId: string,
		idempotencyKey: string,
	) => Promise<InvoiceProfile>;
}

export function useInvoiceProfiles(): UseInvoiceProfilesResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.invoiceProfiles(identity);

	const profilesQuery = useQuery({
		queryKey,
		queryFn: accountQueryFn(
			status,
			async () => (await fetchInvoiceProfiles()).records,
		),
	});

	const invalidate = async () => {
		await queryClient.invalidateQueries({ queryKey });
	};

	const createMutation = useMutation({
		mutationFn: ({
			input,
			idempotencyKey,
		}: {
			input: CreateInvoiceProfileInput;
			idempotencyKey: string;
		}) => createInvoiceProfile(input, idempotencyKey),
		onSuccess: (created) => {
			queryClient.setQueryData<InvoiceProfile[]>(queryKey, (current = []) => {
				const next = created.isDefault
					? current.map((profile) => ({ ...profile, isDefault: false }))
					: current;
				if (next.some((profile) => profile.profileId === created.profileId)) {
					return next;
				}
				return [...next, created];
			});
		},
		onSettled: invalidate,
	});

	const updateMutation = useMutation({
		mutationFn: ({
			profileId,
			input,
			idempotencyKey,
		}: {
			profileId: string;
			input: UpdateInvoiceProfileInput;
			idempotencyKey: string;
		}) => updateInvoiceProfile(profileId, input, idempotencyKey),
		onSuccess: (updated) => {
			queryClient.setQueryData<InvoiceProfile[]>(queryKey, (current = []) =>
				current.map((profile) =>
					profile.profileId === updated.profileId ? updated : profile,
				),
			);
		},
		onSettled: invalidate,
	});

	const removeMutation = useMutation({
		mutationFn: ({
			profileId,
			idempotencyKey,
		}: {
			profileId: string;
			idempotencyKey: string;
		}) => deleteInvoiceProfile(profileId, idempotencyKey),
		onSuccess: (deleted, { profileId }) => {
			if (!deleted) return;
			queryClient.setQueryData<InvoiceProfile[]>(queryKey, (current = []) =>
				current.filter((profile) => profile.profileId !== profileId),
			);
		},
		onSettled: invalidate,
	});

	const setDefaultMutation = useMutation({
		mutationFn: ({
			profileId,
			idempotencyKey,
		}: {
			profileId: string;
			idempotencyKey: string;
		}) => setDefaultInvoiceProfile(profileId, idempotencyKey),
		onSettled: invalidate,
	});

	const profiles = useMemo(
		() => (status === "signedIn" && profilesQuery.data) || [],
		[status, profilesQuery.data],
	);

	return {
		profiles,
		defaultProfile: profiles.find((profile) => profile.isDefault) ?? null,
		loading: accountQueryPending(status, profilesQuery.isPending),
		error:
			profilesQuery.error instanceof Error ? profilesQuery.error.message : null,
		refresh: async () => {
			await profilesQuery.refetch();
		},
		create: (input, idempotencyKey) =>
			createMutation.mutateAsync({ input, idempotencyKey }),
		update: (profileId, input, idempotencyKey) =>
			updateMutation.mutateAsync({ profileId, input, idempotencyKey }),
		remove: (profileId, idempotencyKey) =>
			removeMutation.mutateAsync({ profileId, idempotencyKey }),
		setDefault: (profileId, idempotencyKey) =>
			setDefaultMutation.mutateAsync({ profileId, idempotencyKey }),
	};
}
