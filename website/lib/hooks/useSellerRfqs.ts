"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import type {
	DeclineRfqPublicationRequestSchema,
	SubmitSellerResponseRequestSchema,
	WithdrawSellerResponseRequestSchema,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { sellerProcurementClient } from "@/lib/connect/procurement";
import { queryKeys } from "@/lib/query/keys";
import { hasCapability } from "@/lib/seller/store";
import { useQueryIdentity } from "./useQueryIdentity";
import { useSellerSelf } from "./useSellerSelf";

export const SELLER_RFQS_PAGE_SIZE = 20;

function useCanQuote(): boolean {
	const identity = useQueryIdentity();
	const { data } = useSellerSelf();
	return (
		identity.activeRole === "seller" &&
		hasCapability(data, SellerCapability.MARKETING)
	);
}

export function useSellerRfqList() {
	const identity = useQueryIdentity();
	const enabled = useCanQuote();
	return useInfiniteQuery({
		queryKey: queryKeys.seller.rfqList(identity),
		queryFn: ({ pageParam, signal }) =>
			sellerProcurementClient().listSellerPublications(
				{ pageSize: SELLER_RFQS_PAGE_SIZE, pageToken: pageParam },
				{ signal },
			),
		initialPageParam: "",
		getNextPageParam: (last) => last.nextPageToken || undefined,
		enabled,
	});
}

export function useSellerRfq(publicationId: string) {
	const identity = useQueryIdentity();
	const enabled = useCanQuote();
	return useQuery({
		queryKey: queryKeys.seller.rfq(identity, publicationId),
		queryFn: ({ signal }) =>
			sellerProcurementClient().getSellerPublication(
				{ publicationId },
				{ signal },
			),
		enabled,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
	});
}

export type SubmitQuoteInput = MessageInitShape<
	typeof SubmitSellerResponseRequestSchema
>;

export function useSellerRfqCommands() {
	const queryClient = useQueryClient();
	const identity = useQueryIdentity();
	const invalidate = () =>
		queryClient.invalidateQueries({
			queryKey: queryKeys.seller.rfqs(identity),
		});
	const submit = useMutation({
		mutationFn: (request: SubmitQuoteInput) =>
			sellerProcurementClient().submitSellerResponse(request),
		onSuccess: invalidate,
		retry: false,
	});
	const withdraw = useMutation({
		mutationFn: (
			request: MessageInitShape<typeof WithdrawSellerResponseRequestSchema>,
		) => sellerProcurementClient().withdrawSellerResponse(request),
		onSuccess: invalidate,
		retry: false,
	});
	const decline = useMutation({
		mutationFn: (
			request: MessageInitShape<typeof DeclineRfqPublicationRequestSchema>,
		) => sellerProcurementClient().declineRfqPublication(request),
		onSuccess: invalidate,
		retry: false,
	});
	return { submit, withdraw, decline };
}
