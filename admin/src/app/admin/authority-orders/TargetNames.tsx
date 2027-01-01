import type {
	AuthorityOrder,
	AuthorityOrderTarget,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/authority_order_pb";
import {
	AccountReference,
	StoreReference,
} from "@/components/reference/Reference";

export function TargetName({ target }: { target: AuthorityOrderTarget }) {
	if (target.storeId === "")
		return (
			<>
				帳號 <AccountReference id={target.accountId} /> 的全部店家
			</>
		);
	const covered = target.coveredStores.find(
		(store) => store.storeId === target.storeId,
	);
	return (
		<StoreReference
			id={target.storeId}
			name={covered?.storeName || target.storeName}
			href={null}
		/>
	);
}

export function NamedStores({
	order,
}: {
	order: Pick<AuthorityOrder, "targets">;
}) {
	const names = new Map<string, string>();
	for (const target of order.targets) {
		for (const store of target.coveredStores) {
			if (!names.has(store.storeId)) names.set(store.storeId, store.storeName);
		}
	}
	const first = names.entries().next().value;
	if (!first)
		return order.targets.length === 0 ? (
			"-"
		) : (
			<TargetName target={order.targets[0]} />
		);
	return (
		<>
			<StoreReference id={first[0]} name={first[1]} />
			{names.size > 1 && ` 等 ${names.size} 家`}
		</>
	);
}
