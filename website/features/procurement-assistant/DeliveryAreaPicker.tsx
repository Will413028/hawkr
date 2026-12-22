"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import { AddressPickerSheet } from "@/components/shared/AddressPickerSheet";
import AppIcon from "@/components/shared/AppIcon";
import Button from "@/components/ui/Button";
import { TownFields } from "@/features/account/screens/addresses/TownFields";
import { useAddresses } from "@/lib/hooks/useAddresses";
import { deliveryAreaText } from "./session-logic";
import type { DeliveryArea } from "./types";

interface DeliveryAreaPickerProps {
	pending: boolean;
	returnPath: string;
	autoFocus?: boolean;
	onPick: (area: DeliveryArea, label: string) => void;
}

export default function DeliveryAreaPicker({
	pending,
	returnPath,
	autoFocus = false,
	onPick,
}: DeliveryAreaPickerProps) {
	const t = useTranslations("procurementAssistant");
	const { addresses, loading } = useAddresses();
	const [open, setOpen] = React.useState(false);
	const [county, setCounty] = React.useState("");
	const [town, setTown] = React.useState("");
	const addressBookRef = React.useRef<HTMLButtonElement & HTMLAnchorElement>(
		null,
	);
	const close = React.useCallback(() => setOpen(false), []);

	React.useEffect(() => {
		if (!autoFocus) return;
		const frame = requestAnimationFrame(() => addressBookRef.current?.focus());
		return () => cancelAnimationFrame(frame);
	}, [autoFocus]);

	const pick = (administrativeArea: string, locality: string) => {
		const area = { regionCode: "TW", administrativeArea, locality };
		onPick(area, deliveryAreaText(area) || t("deliveryAreaLabel"));
	};

	return (
		<div className="flex flex-col gap-3">
			<TownFields
				countyCode={county}
				locality={town}
				onChange={(nextCounty, nextTown) => {
					setCounty(nextCounty);
					setTown(nextTown);
				}}
				disabled={pending}
			/>
			<div className="flex flex-wrap gap-2">
				<Button
					type="button"
					size="lg"
					disabled={pending || !county || !town}
					onClick={() => pick(county, town)}
				>
					{t("confirmDeliveryArea")}
				</Button>
				<Button
					ref={addressBookRef}
					type="button"
					size="lg"
					variant="bordered"
					disabled={pending}
					startContent={<AppIcon name="pin" size={18} aria-hidden="true" />}
					onClick={() => setOpen(true)}
				>
					{t("useAddressBookArea")}
				</Button>
			</div>
			<AddressPickerSheet
				open={open}
				addresses={addresses}
				selectedId={null}
				loading={loading}
				returnPath={returnPath}
				onSelect={(id) => {
					const picked = addresses.find((address) => address.id === id);
					if (picked) pick(picked.administrativeArea, picked.locality);
				}}
				onClose={close}
			/>
		</div>
	);
}
