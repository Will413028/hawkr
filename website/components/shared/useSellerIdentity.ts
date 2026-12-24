"use client";

import { useSellerSelf } from "@/lib/hooks/useSellerSelf";
import {
	isStoreClosed,
	isStoreClosing,
	isStoreMissing,
	isStoreSuspended,
	needsOnboarding,
	storeImageUrls,
} from "@/lib/seller/store";

export function useSellerIdentity() {
	const { data: self, error, loading } = useSellerSelf();

	const profileMissing =
		isStoreMissing(error) ||
		(!loading && !error && self !== null && !self.store?.id);

	const store = self?.store;
	const storeName = store?.storeName || "我的商店";
	const ownerName = store?.storeName || "";
	const sellerId = store?.storeCode || store?.id || "";
	const avatar = storeImageUrls(store).logoUrl ?? null;

	const isClosing = isStoreClosing(self);

	const isClosed = isStoreClosed(self);

	const setupIncomplete =
		profileMissing ||
		(self !== null && !isClosing && !isClosed && needsOnboarding(self));

	const isSuspended = isStoreSuspended(self);

	return {
		avatar,
		isClosed,
		isClosing,
		isSuspended,
		loading,
		ownerName,
		profileMissing,
		seller: self,
		sellerId,
		setupIncomplete,
		storeName,
	};
}
