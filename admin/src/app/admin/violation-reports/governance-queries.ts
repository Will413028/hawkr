import type { DescMessage, DescMethodUnary } from "@bufbuild/protobuf";
import { createConnectQueryKey } from "@connectrpc/connect-query";
import { SellerGovernanceAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { useQueryClient } from "@tanstack/react-query";

function keyOf<I extends DescMessage, O extends DescMessage>(
	schema: DescMethodUnary<I, O>,
) {
	return createConnectQueryKey({ schema, cardinality: undefined });
}

export function useInvalidateGovernance(): () => void {
	const queryClient = useQueryClient();
	return () => {
		const G = SellerGovernanceAdminService.method;
		for (const queryKey of [
			keyOf(G.getReport),
			keyOf(G.listReports),
			keyOf(G.getCase),
			keyOf(G.listCases),
			keyOf(G.listMeasures),
			keyOf(G.listCaseNotes),
			keyOf(G.listCaseInquiries),
			keyOf(G.getAuthorityOrder),
			keyOf(G.listAuthorityOrders),
			keyOf(SellerAdminService.method.getStore),
		]) {
			void queryClient.invalidateQueries({ queryKey });
		}
	};
}
