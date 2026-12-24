"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";
import {
	type Address,
	type AddressBook,
	type AddressInput,
	type AddressUpdate,
	createAddress,
	deleteAddress,
	fetchAddressBook,
	setDefaultAddress,
	updateAddress,
} from "@/lib/addresses/repo";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { optionalErrorText } from "@/lib/connect/error-text";
import { UserFacingError } from "@/lib/errors/user-facing-error";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

interface UseAddressesResult {
	addresses: Address[];
	enabledRegionCodes: string[];
	defaultAddress: Address | null;
	loading: boolean;
	error: string | null;
	refresh: () => Promise<void>;
	create: (body: AddressInput) => Promise<void>;
	update: (
		id: string | number,
		etag: string,
		body: AddressUpdate,
	) => Promise<void>;
	remove: (id: string | number) => Promise<void>;
	setDefault: (id: string | number) => Promise<void>;
}

type AddressListSnapshot = AddressBook | undefined;

const EMPTY_REGION_CODES: string[] = [];
const EMPTY_ADDRESSES: Address[] = [];
const EMPTY_BOOK: AddressBook = {
	addresses: EMPTY_ADDRESSES,
	enabledRegionCodes: EMPTY_REGION_CODES,
};

function applyDefault(addresses: Address[], id: string | number): Address[] {
	const targetId = String(id);
	return addresses.map((address) => ({
		...address,
		isDefault: String(address.id) === targetId,
	}));
}

export function useAddresses(): UseAddressesResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const defaults = useDefaultErrorText();
	const queryClient = useQueryClient();
	const queryKey = queryKeys.buyer.addresses(identity);
	const addressesQuery = useQuery({
		queryKey,
		queryFn: accountQueryFn(status, fetchAddressBook),
	});

	const invalidateAddresses = async () => {
		await queryClient.invalidateQueries({
			queryKey,
		});
	};

	const setAddresses = (update: (current: Address[]) => Address[]) => {
		queryClient.setQueryData<AddressBook>(queryKey, (book = EMPTY_BOOK) => ({
			enabledRegionCodes: book.enabledRegionCodes,
			addresses: update(book.addresses),
		}));
	};

	const createMutation = useMutation({
		mutationFn: createAddress,
		onSuccess: (created) => {
			if (!created) return;
			setAddresses((current) => {
				const next = created.isDefault
					? current.map((address) => ({ ...address, isDefault: false }))
					: current;
				if (next.some((address) => address.id === created.id)) return next;
				return [created, ...next];
			});
		},
		onSettled: invalidateAddresses,
	});
	const updateMutation = useMutation({
		mutationFn: ({
			id,
			etag,
			body,
		}: {
			id: string | number;
			etag: string;
			body: AddressUpdate;
		}) => updateAddress(id, etag, body),
		onMutate: async ({ id, body }) => {
			await queryClient.cancelQueries({ queryKey });
			const previous = queryClient.getQueryData<AddressBook>(queryKey);
			setAddresses((current) =>
				current.map((address) => {
					if (String(address.id) !== String(id)) {
						return body.isDefault ? { ...address, isDefault: false } : address;
					}
					const { address: area, ...rest } = body;
					return { ...address, ...rest, ...area, id: String(id) };
				}),
			);
			return { previous };
		},
		onError: (
			_error,
			_variables,
			context?: { previous: AddressListSnapshot },
		) => {
			queryClient.setQueryData(queryKey, context?.previous);
		},
		onSettled: invalidateAddresses,
	});
	const removeMutation = useMutation({
		mutationFn: deleteAddress,
		onMutate: async (id) => {
			await queryClient.cancelQueries({ queryKey });
			const previous = queryClient.getQueryData<AddressBook>(queryKey);
			setAddresses((current) => {
				const next = current.filter(
					(address) => String(address.id) !== String(id),
				);
				if (next.some((address) => address.isDefault)) return next;
				return next.map((address, index) => ({
					...address,
					isDefault: index === 0,
				}));
			});
			return { previous };
		},
		onError: (
			_error,
			_variables,
			context?: { previous: AddressListSnapshot },
		) => {
			queryClient.setQueryData(queryKey, context?.previous);
		},
		onSettled: invalidateAddresses,
	});
	const setDefaultMutation = useMutation({
		mutationFn: async (id: string | number) => {
			const cached = queryClient.getQueryData<AddressBook>(queryKey);
			const target = cached?.addresses.find(
				(address) => String(address.id) === String(id),
			);
			if (!target) throw new UserFacingError("地址版本資訊不存在，請重新載入");
			await setDefaultAddress(id, target.etag);
		},
		onMutate: async (id) => {
			await queryClient.cancelQueries({ queryKey });
			const previous = queryClient.getQueryData<AddressBook>(queryKey);
			setAddresses((current) => applyDefault(current, id));
			return { previous };
		},
		onError: (
			_error,
			_variables,
			context?: { previous: AddressListSnapshot },
		) => {
			queryClient.setQueryData(queryKey, context?.previous);
		},
		onSettled: invalidateAddresses,
	});

	const addresses = useMemo(
		() => (status === "signedIn" && addressesQuery.data?.addresses) || [],
		[status, addressesQuery.data],
	);
	const mutationError =
		createMutation.error ??
		updateMutation.error ??
		removeMutation.error ??
		setDefaultMutation.error;
	const error = optionalErrorText(
		addressesQuery.error ?? mutationError,
		defaults,
	);

	return {
		addresses,
		enabledRegionCodes:
			(status === "signedIn" && addressesQuery.data?.enabledRegionCodes) ||
			EMPTY_REGION_CODES,
		defaultAddress: addresses.find((a) => a.isDefault) ?? null,
		loading: accountQueryPending(status, addressesQuery.isPending),
		error,
		refresh: async () => {
			await addressesQuery.refetch();
		},
		create: async (body) => {
			await createMutation.mutateAsync(body);
		},
		update: (id, etag, body) => updateMutation.mutateAsync({ id, etag, body }),
		remove: (id) => removeMutation.mutateAsync(id),
		setDefault: (id) => setDefaultMutation.mutateAsync(id),
	};
}
