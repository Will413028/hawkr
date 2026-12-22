"use client";

import * as React from "react";
import { AddressPickerSheet } from "@/components/shared/AddressPickerSheet";
import { useAddresses } from "@/lib/hooks/useAddresses";
import { deliveryAreaText } from "./session-logic";

interface DeliveryAddressSheetProps {
	returnPath: string;
	fallbackLabel: string;
	onPick: (addressId: string, addressLabel: string) => void;
	onClose: () => void;
}

export default function DeliveryAddressSheet({
	returnPath,
	fallbackLabel,
	onPick,
	onClose,
}: DeliveryAddressSheetProps) {
	const { addresses, loading } = useAddresses();

	return (
		<AddressPickerSheet
			open
			addresses={addresses}
			selectedId={null}
			loading={loading}
			returnPath={returnPath}
			onSelect={(id) => {
				const picked = addresses.find((address) => address.id === id);
				if (!picked) return;
				onPick(
					picked.id,
					deliveryAreaText({
						regionCode: "TW",
						administrativeArea: picked.administrativeArea,
						locality: picked.locality,
					}) || fallbackLabel,
				);
			}}
			onClose={onClose}
		/>
	);
}
