import type { DescMessage, DescMethodUnary } from "@bufbuild/protobuf";
import { createConnectQueryKey } from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { useQueryClient } from "@tanstack/react-query";

function keyOf<I extends DescMessage, O extends DescMessage>(
	schema: DescMethodUnary<I, O>,
) {
	return createConnectQueryKey({ schema, cardinality: undefined });
}

export function useInvalidateAuthority(): () => void {
	const queryClient = useQueryClient();
	return () => {
		const M = ModerationAdminService.method;
		for (const queryKey of [
			keyOf(M.listMeasures),
			keyOf(M.getAuthorityOrder),
			keyOf(M.listAuthorityOrders),
			keyOf(SellerAdminService.method.getStore),
		]) {
			void queryClient.invalidateQueries({ queryKey });
		}
	};
}
