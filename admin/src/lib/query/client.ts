import { ConnectError } from "@connectrpc/connect";
import { QueryClient } from "@tanstack/react-query";

export function shouldRetryQuery(failureCount: number, error: unknown) {
	return !(error instanceof ConnectError) && failureCount < 1;
}

export function createAppQueryClient() {
	return new QueryClient({
		defaultOptions: {
			queries: {
				refetchOnWindowFocus: false,
				retry: shouldRetryQuery,
				staleTime: 30_000,
			},
			mutations: {
				retry: false,
			},
		},
	});
}
