export const storesById = ({ ids }: { ids: string[] }) => ({
	stores: ids.map((id) => ({
		id,
		storeName: `名稱${id}`,
		storeCode: `C-${id}`,
	})),
});

export const adminsById = ({ ids }: { ids: string[] }) => ({
	admins: ids.map((id) => ({ id, email: `${id}@example.com` })),
});

export const accountReferencesById = ({
	accountIds,
	buyerIds,
}: {
	accountIds: string[];
	buyerIds: string[];
}) => ({
	references: [
		...accountIds.map((id) => ({
			accountId: id,
			buyerId: `buyer-of-${id}`,
			displayName: `名稱${id}`,
		})),
		...buyerIds.map((id) => ({
			accountId: `account-of-${id}`,
			buyerId: id,
			displayName: `名稱${id}`,
		})),
	],
});
