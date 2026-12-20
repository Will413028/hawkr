"use client";

import { create } from "@bufbuild/protobuf";
import { CartSchema } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { accountQueryFn, accountQueryPending } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import type { Cart, CartLine } from "@/lib/cart";
import {
	addToCart,
	CART_UPDATED_EVENT,
	chooseShipping,
	clearCart,
	loadCart,
	removeFromCart,
	setCartQuantity,
} from "@/lib/cart";
import { actionErrorText } from "@/lib/connect/error-text";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import type { QueryIdentity } from "@/lib/query/keys";
import { queryKeys } from "@/lib/query/keys";
import { useQueryIdentity } from "./useQueryIdentity";

export const EMPTY_SKU_IDS: readonly string[] = [];

export interface MutationOutcome {
	ok: boolean;
	error?: string;
}

interface UseCartResult {
	cart: Cart;
	groups: Cart["groups"];
	items: CartLine[];
	totalQuantity: number;
	loading: boolean;
	refreshing: boolean;
	selectionPreviewReady: boolean;
	error: string | null;
	refresh: () => Promise<void>;
	add: (skuId: string, quantity: number) => Promise<MutationOutcome>;
	updateQty: (skuId: string, n: number) => Promise<MutationOutcome>;
	remove: (skuId: string) => Promise<MutationOutcome>;
	clear: () => Promise<MutationOutcome>;
	selectShipping: (
		storeId: string,
		optionHandle: string,
	) => Promise<MutationOutcome>;
}

function queryKeyForCart(
	identity: QueryIdentity,
	selectedSkuIds: readonly string[],
) {
	return [...queryKeys.checkout.cart(identity), [...selectedSkuIds]] as const;
}

export function useCart(
	selectedSkuIds: readonly string[] = EMPTY_SKU_IDS,
): UseCartResult {
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const defaults = useDefaultErrorText();
	const selectedKeyContent = JSON.stringify(
		[...new Set(selectedSkuIds)].sort(),
	);
	const selectedKey = React.useMemo(
		() => JSON.parse(selectedKeyContent) as string[],
		[selectedKeyContent],
	);
	const cartKey = React.useMemo(
		() => queryKeyForCart(identity, selectedKey),
		[identity, selectedKey],
	);
	const fetchSelection = React.useCallback(
		async (selectedSkuIds: readonly string[]) => {
			const queryKey = queryKeyForCart(identity, selectedSkuIds);
			await queryClient.cancelQueries({ queryKey, exact: true });
			return queryClient.fetchQuery({
				queryKey,
				queryFn: () => loadCart(selectedSkuIds),
				staleTime: 0,
			});
		},
		[identity, queryClient],
	);
	const [mutationError, setMutationError] = React.useState<string | null>(null);
	const [selectionReadPending, setSelectionReadPending] = React.useState(false);
	const cartQuery = useQuery({
		queryKey: cartKey,
		queryFn: accountQueryFn(status, () => loadCart(selectedKey)),
		staleTime: 0,
		refetchOnMount: "always",
		refetchOnWindowFocus: "always",
		refetchOnReconnect: "always",
		placeholderData: (previous) => previous,
	});
	const cart =
		(status === "signedIn" ? cartQuery.data : undefined) ??
		create(CartSchema, {});
	const items = React.useMemo(
		() => cart.groups.flatMap((group) => group.lines),
		[cart.groups],
	);
	const loading = accountQueryPending(status, cartQuery.isPending);
	const refreshing = cartQuery.isFetching;
	const selectionPreviewReady =
		!selectionReadPending &&
		!cartQuery.isPlaceholderData &&
		!cartQuery.isFetching &&
		!cartQuery.error;
	const error =
		mutationError ??
		(cartQuery.error ? actionErrorText(cartQuery.error, defaults) : null);
	const mutatingRef = React.useRef(false);

	const refresh = React.useCallback(async () => {
		setMutationError(null);
		await cartQuery.refetch();
		setSelectionReadPending(false);
	}, [cartQuery.refetch]);

	React.useEffect(() => {
		if (typeof window === "undefined") return;
		const onUpdated = (event: Event) => {
			if (mutatingRef.current) return;
			const updatedCart = (event as CustomEvent<Cart | undefined>).detail;
			if (!updatedCart) {
				void refresh();
				return;
			}
			const currentSkuIds = new Set(
				updatedCart.groups.flatMap((group) =>
					group.lines.map((line) => line.skuId),
				),
			);
			const nextSelectedSkuIds = selectedKey.filter((id) =>
				currentSkuIds.has(id),
			);
			void (async () => {
				try {
					const nextCart = nextSelectedSkuIds.length
						? await fetchSelection(nextSelectedSkuIds)
						: updatedCart;
					queryClient.setQueryData(cartKey, nextCart);
					queryClient.setQueryData(
						queryKeyForCart(identity, nextSelectedSkuIds),
						nextCart,
					);
					setMutationError(null);
				} catch (err) {
					setMutationError(actionErrorText(err, defaults));
				}
			})();
		};
		window.addEventListener(CART_UPDATED_EVENT, onUpdated);
		return () => window.removeEventListener(CART_UPDATED_EVENT, onUpdated);
	}, [
		cartKey,
		defaults,
		fetchSelection,
		identity,
		queryClient,
		refresh,
		selectedKey,
	]);

	const cartMutation = useMutation({
		mutationFn: async ({
			call,
			removedSkuIds,
		}: {
			call: () => Promise<Cart>;
			removedSkuIds: readonly string[];
		}) => {
			const writtenCart = await call();
			const removed = new Set(removedSkuIds);
			const nextSelectedSkuIds = selectedKey.filter((id) => !removed.has(id));
			return { cart: writtenCart, selectedSkuIds: nextSelectedSkuIds };
		},
		onSuccess: ({ cart: writtenCart, selectedSkuIds: nextSelectedSkuIds }) => {
			const nextQueryKey = queryKeyForCart(identity, nextSelectedSkuIds);
			const isEmptySelection = nextSelectedSkuIds.length === 0;
			if (isEmptySelection) {
				queryClient.setQueryData(nextQueryKey, writtenCart);
			}
			setMutationError(null);
			setSelectionReadPending(nextSelectedSkuIds.length > 0);
			if (nextSelectedSkuIds.length !== selectedKey.length) {
				void queryClient.invalidateQueries({ queryKey: cartKey, exact: true });
			}
			if (!isEmptySelection) {
				void fetchSelection(nextSelectedSkuIds)
					.then(() => setSelectionReadPending(false))
					.catch(() => {});
			}
		},
	});

	const runMutation = React.useCallback(
		async (
			call: () => Promise<Cart>,
			removedSkuIds: readonly string[] = [],
		): Promise<MutationOutcome> => {
			mutatingRef.current = true;
			try {
				await cartMutation.mutateAsync({ call, removedSkuIds });
				return { ok: true };
			} catch (err) {
				const message = actionErrorText(err, defaults);
				setMutationError(message);
				return { ok: false, error: message };
			} finally {
				mutatingRef.current = false;
			}
		},
		[cartMutation.mutateAsync, defaults],
	);

	const add = React.useCallback(
		(skuId: string, quantity: number) =>
			runMutation(() => addToCart(skuId, quantity)),
		[runMutation],
	);

	const updateQty = React.useCallback(
		(skuId: string, quantity: number) =>
			runMutation(
				() => setCartQuantity(skuId, quantity),
				quantity <= 0 ? [skuId] : EMPTY_SKU_IDS,
			),
		[runMutation],
	);

	const remove = React.useCallback(
		(skuId: string) => runMutation(() => removeFromCart(skuId), [skuId]),
		[runMutation],
	);

	const selectShipping = React.useCallback(
		(storeId: string, optionHandle: string) =>
			runMutation(() => chooseShipping(storeId, optionHandle, selectedKey)),
		[runMutation, selectedKey],
	);

	const clearPendingRef = React.useRef<Promise<MutationOutcome> | null>(null);
	const clearAll = React.useCallback(() => {
		if (clearPendingRef.current) return clearPendingRef.current;
		const skuIds = items.map((item) => item.skuId);
		if (skuIds.length === 0) return Promise.resolve({ ok: true });
		const pending = runMutation(() => clearCart(skuIds), skuIds).finally(() => {
			if (clearPendingRef.current === pending) clearPendingRef.current = null;
		});
		clearPendingRef.current = pending;
		return pending;
	}, [items, runMutation]);

	return {
		cart,
		groups: cart.groups,
		items,
		totalQuantity: cart.totalQuantity,
		loading,
		refreshing,
		selectionPreviewReady,
		error,
		refresh,
		add,
		updateQty,
		remove,
		clear: clearAll,
		selectShipping,
	};
}
