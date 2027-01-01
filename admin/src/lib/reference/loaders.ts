import { createClient, type Transport } from "@connectrpc/connect";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { createBatcher } from "./batcher";

export type ReferenceKind = "store" | "admin" | "account" | "buyer";

export interface ReferenceRecord {
	name: string;
	code?: string;
	accountId?: string;
	deleted?: boolean;
}

function createLoaders(transport: Transport) {
	const identity = createClient(IdentityAdminService, transport);
	const store = createBatcher<ReferenceRecord>(async (ids) => {
		const res = await createClient(
			SellerAdminService,
			transport,
		).batchGetStores({ ids });
		return new Map(
			res.stores.map((found) => [
				found.id,
				{
					name: found.storeName,
					code: found.storeCode,
					accountId: found.accountId,
					deleted: !found.storeName && found.status === StoreStatus.CLOSED,
				},
			]),
		);
	});
	const admin = createBatcher<ReferenceRecord>(async (ids) => {
		const res = await identity.batchGetAdmins({ ids });
		return new Map(
			res.admins.map((found) => [found.id, { name: found.email }]),
		);
	});
	const person = createBatcher<ReferenceRecord>(async (keys) => {
		const idsOf = (kind: string) =>
			keys
				.filter((key) => key.startsWith(`${kind}:`))
				.map((key) => key.slice(kind.length + 1));
		const res = await identity.batchGetAccountReferences({
			accountIds: idsOf("account"),
			buyerIds: idsOf("buyer"),
		});
		return new Map(
			res.references.flatMap((found) => {
				const record = {
					name: found.displayName || found.maskedEmail,
					accountId: found.accountId,
					deleted: found.deleted,
				};
				return [
					[`account:${found.accountId}`, record] as const,
					[`buyer:${found.buyerId}`, record] as const,
				];
			}),
		);
	});
	return {
		store,
		admin,
		account: (id: string) => person(`account:${id}`),
		buyer: (id: string) => person(`buyer:${id}`),
	};
}

const loadersByTransport = new WeakMap<
	Transport,
	ReturnType<typeof createLoaders>
>();

export function referenceLoaders(transport: Transport) {
	let loaders = loadersByTransport.get(transport);
	if (!loaders) {
		loaders = createLoaders(transport);
		loadersByTransport.set(transport, loaders);
	}
	return loaders;
}
