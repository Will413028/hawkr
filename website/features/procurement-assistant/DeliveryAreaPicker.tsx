"use client";

import {
	DEFAULT_REGION_CODE,
	hasRegionDataset,
} from "@hawkr/twaddr/postal-address";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import { AddressPickerSheet } from "@/components/shared/AddressPickerSheet";
import AppIcon from "@/components/shared/AppIcon";
import { AddressFields } from "@/components/shared/address/AddressFields";
import Button from "@/components/ui/Button";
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
	const locale = useLocale();
	const { addresses, enabledRegionCodes, loading } = useAddresses();
	const [open, setOpen] = React.useState(false);
	const [pickedRegion, setPickedRegion] = React.useState("");
	const region = pickedRegion || (enabledRegionCodes[0] ?? DEFAULT_REGION_CODE);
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

	const pick = (area: DeliveryArea) => {
		onPick(area, deliveryAreaText(area, locale) || t("deliveryAreaLabel"));
	};
	const incomplete = hasRegionDataset(region)
		? !county || !town
		: !town.trim();

	return (
		<div className="flex flex-col gap-3">
			<AddressFields
				regionCode={region}
				administrativeArea={county}
				locality={town}
				enabledRegionCodes={enabledRegionCodes}
				onChange={(next) => {
					setPickedRegion(next.regionCode);
					setCounty(next.administrativeArea);
					setTown(next.locality);
				}}
				disabled={pending}
			/>
			<div className="flex flex-wrap gap-2">
				<Button
					type="button"
					size="lg"
					disabled={pending || incomplete}
					onClick={() =>
						pick({
							regionCode: region,
							administrativeArea: county,
							locality: town,
						})
					}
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
					if (picked) {
						pick({
							regionCode: picked.regionCode,
							administrativeArea: picked.administrativeArea,
							locality: picked.locality,
						});
					}
				}}
				onClose={close}
			/>
		</div>
	);
}
