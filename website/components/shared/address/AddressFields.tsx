"use client";

import { COUNTIES, townsByCounty } from "@hawkr/twaddr/lookup";
import { hasRegionDataset, regionName } from "@hawkr/twaddr/postal-address";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import { Dropdown, Input } from "@/components/ui";

export interface AddressAreaValue {
	regionCode: string;
	administrativeArea: string;
	locality: string;
	postalCode: string;
}

interface AddressFieldsProps {
	regionCode: string;
	administrativeArea: string;
	locality: string;
	postalCode?: string;
	enabledRegionCodes?: readonly string[];
	onChange: (value: AddressAreaValue) => void;
	administrativeAreaError?: string;
	localityError?: string;
	postalCodeError?: string;
	disabled?: boolean;
	areaLocked?: boolean;
	required?: boolean;
	administrativeAreaLabel?: string;
	localityLabel?: string;
}

const COUNTY_ITEMS = COUNTIES.map((c) => ({ value: c.code, label: c.name }));

export function AddressFields({
	regionCode,
	administrativeArea,
	locality,
	postalCode,
	enabledRegionCodes = [],
	onChange,
	administrativeAreaError,
	localityError,
	postalCodeError,
	disabled = false,
	areaLocked = false,
	required = true,
	administrativeAreaLabel,
	localityLabel,
}: AddressFieldsProps) {
	const change = (patch: Partial<AddressAreaValue>) =>
		onChange({
			regionCode,
			administrativeArea,
			locality,
			postalCode: postalCode ?? "",
			...patch,
		});
	const areaDisabled = disabled || areaLocked;

	return (
		<>
			{enabledRegionCodes.some((code) => code !== regionCode) ? (
				<RegionSelect
					regionCode={regionCode}
					enabledRegionCodes={enabledRegionCodes}
					disabled={areaDisabled}
					onChange={(next) => {
						if (next === regionCode) return;
						onChange({
							regionCode: next,
							administrativeArea: "",
							locality: "",
							postalCode: "",
						});
					}}
				/>
			) : null}
			{hasRegionDataset(regionCode) ? (
				<TownFields
					countyCode={administrativeArea}
					locality={locality}
					onChange={(nextCounty, nextTown) =>
						change({ administrativeArea: nextCounty, locality: nextTown })
					}
					countyError={administrativeAreaError}
					townError={localityError}
					disabled={areaDisabled}
					required={required}
					countyLabel={administrativeAreaLabel}
					townLabel={localityLabel}
				/>
			) : (
				<FreeTextFields
					administrativeArea={administrativeArea}
					locality={locality}
					postalCode={postalCode}
					onChange={change}
					administrativeAreaError={administrativeAreaError}
					localityError={localityError}
					postalCodeError={postalCodeError}
					areaDisabled={areaDisabled}
					disabled={disabled}
					administrativeAreaLabel={administrativeAreaLabel}
					localityLabel={localityLabel}
				/>
			)}
		</>
	);
}

function RegionSelect({
	regionCode,
	enabledRegionCodes,
	disabled,
	onChange,
}: {
	regionCode: string;
	enabledRegionCodes: readonly string[];
	disabled: boolean;
	onChange: (regionCode: string) => void;
}) {
	const t = useTranslations("addressFields");
	const locale = useLocale();
	const codes = enabledRegionCodes.includes(regionCode)
		? enabledRegionCodes
		: [...enabledRegionCodes, regionCode];
	return (
		<Dropdown
			label={t("country")}
			variant="bordered"
			size="lg"
			floatingLabel
			value={regionCode}
			onChange={onChange}
			items={codes.map((code) => ({
				value: code,
				label: regionName(code, locale),
			}))}
			disabled={disabled}
		/>
	);
}

function FreeTextFields({
	administrativeArea,
	locality,
	postalCode,
	onChange,
	administrativeAreaError,
	localityError,
	postalCodeError,
	areaDisabled,
	disabled,
	administrativeAreaLabel,
	localityLabel,
}: {
	administrativeArea: string;
	locality: string;
	postalCode?: string;
	onChange: (patch: Partial<AddressAreaValue>) => void;
	administrativeAreaError?: string;
	localityError?: string;
	postalCodeError?: string;
	areaDisabled: boolean;
	disabled: boolean;
	administrativeAreaLabel?: string;
	localityLabel?: string;
}) {
	const t = useTranslations("addressFields");
	return (
		<>
			<Input
				floatingLabel
				variant="bordered"
				size="lg"
				label={administrativeAreaLabel ?? t("administrativeArea")}
				maxLength={100}
				value={administrativeArea}
				onChange={(event) =>
					onChange({ administrativeArea: event.target.value })
				}
				disabled={areaDisabled}
				errorMessage={administrativeAreaError}
				isInvalid={Boolean(administrativeAreaError)}
			/>
			<Input
				floatingLabel
				variant="bordered"
				size="lg"
				label={localityLabel ?? t("locality")}
				maxLength={100}
				value={locality}
				onChange={(event) => onChange({ locality: event.target.value })}
				disabled={areaDisabled}
				errorMessage={localityError}
				isInvalid={Boolean(localityError)}
			/>
			{postalCode === undefined ? null : (
				<Input
					floatingLabel
					variant="bordered"
					size="lg"
					label={t("postalCode")}
					maxLength={16}
					value={postalCode}
					onChange={(event) => onChange({ postalCode: event.target.value })}
					disabled={disabled}
					errorMessage={postalCodeError}
					isInvalid={Boolean(postalCodeError)}
				/>
			)}
		</>
	);
}

function TownFields({
	countyCode,
	locality,
	onChange,
	countyError,
	townError,
	disabled,
	required,
	countyLabel = "縣市",
	townLabel = "鄉鎮市區",
}: {
	countyCode: string;
	locality: string;
	onChange: (countyCode: string, locality: string) => void;
	countyError?: string;
	townError?: string;
	disabled: boolean;
	required: boolean;
	countyLabel?: string;
	townLabel?: string;
}) {
	const towns = React.useMemo(() => townsByCounty(countyCode), [countyCode]);
	const townItems = React.useMemo(
		() => towns.map((t) => ({ value: t.code, label: t.name })),
		[towns],
	);
	const townValue = towns.some((t) => t.code === locality) ? locality : "";
	const canPickTown = towns.length > 0;

	return (
		<>
			<Dropdown
				label={countyLabel}
				placeholder="選擇縣市"
				variant="bordered"
				size="lg"
				floatingLabel
				isRequired={required}
				value={countyCode || undefined}
				onChange={(nextCounty) => {
					const keep = townsByCounty(nextCounty).some(
						(t) => t.code === locality,
					);
					onChange(nextCounty, keep ? locality : "");
				}}
				items={COUNTY_ITEMS}
				searchable
				disabled={disabled}
				noResultsLabel="找不到符合的縣市"
				errorMessage={countyError}
				isInvalid={Boolean(countyError)}
			/>
			<Dropdown
				label={townLabel}
				placeholder={canPickTown ? "選擇鄉鎮市區" : "請先選擇縣市"}
				variant="bordered"
				size="lg"
				floatingLabel
				isRequired={required}
				value={townValue || undefined}
				onChange={(nextTown) => onChange(countyCode, nextTown)}
				items={townItems}
				searchable
				disabled={disabled || !canPickTown}
				noResultsLabel="找不到符合的鄉鎮市區"
				errorMessage={townError}
				isInvalid={Boolean(townError)}
			/>
		</>
	);
}
