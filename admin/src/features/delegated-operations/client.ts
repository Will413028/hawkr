"use client";

import type { DescMethod, Message } from "@bufbuild/protobuf";
import { ConnectError, createClient } from "@connectrpc/connect";
import { createConnectQueryKey, useTransport } from "@connectrpc/connect-query";
import {
	classifyError,
	factsFromError,
	isNoResponse,
} from "@hawkr/api/connect/errors";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import type { QueryClient } from "@tanstack/react-query";
import { useMemo } from "react";

export function useDelegationClient() {
	const transport = useTransport();
	return useMemo(
		() => createClient(DelegationAdminService, transport),
		[transport],
	);
}

export function invalidateDelegationReads(queryClient: QueryClient) {
	return queryClient.invalidateQueries({
		queryKey: createConnectQueryKey({
			schema: DelegationAdminService,
			cardinality: undefined,
		}),
	});
}

export function keepsRequestId(
	caught: unknown,
	method: DescMethod,
	request: Message,
): boolean {
	if (caught instanceof ConnectError) {
		return (
			classifyError(factsFromError(caught, method, request)).action === "retry"
		);
	}
	return isNoResponse(caught);
}
