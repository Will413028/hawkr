"use client";

import {
	type ShippingOption,
	ShippingRateKind,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	DEFAULT_REGION_CODE,
	hasRegionDataset,
} from "@hawkr/twaddr/postal-address";
import { sellerShippingRateKind } from "@hawkr/ui-text/keys";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import { AddressFields } from "@/components/shared/address/AddressFields";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { Dropdown } from "@/components/ui/Dropdown";
import { Input } from "@/components/ui/Input";
import { useUiText } from "@/lib/i18n/ui-text";
import {
	blankRate,
	chargesAdditionalItems,
	type MemberDraft,
	memberKey,
	memberLabel,
	memberOf,
	membersConflict,
	overlapsAny,
	type RateDraft,
	type RateField,
	type ZoneDraft,
	type ZoneField,
	zoneProblems,
} from "./shippingProfileModel";

const KINDS = [ShippingRateKind.FLAT, ShippingRateKind.PER_ITEM] as const;

export function useRegionName(): (code: string) => string {
	const locale = useLocale();
	return React.useMemo(() => {
		const names = new Intl.DisplayNames([locale], { type: "region" });
		return (code: string) => names.of(code) ?? code;
	}, [locale]);
}

export default function ZoneDialog({
	open,
	zone,
	options,
	regionCodes,
	otherMembers,
	serverErrors,
	rateServerErrors,
	onSave,
	onClose,
}: {
	open: boolean;
	zone: ZoneDraft;
	options: readonly ShippingOption[];
	regionCodes: readonly string[];
	otherMembers: readonly MemberDraft[];
	serverErrors: Partial<Record<ZoneField, string>>;
	rateServerErrors: (rateIndex: number) => Partial<Record<RateField, string>>;
	onSave: (zone: ZoneDraft) => void;
	onClose: () => void;
}) {
	const t = useTranslations("sellerShippingProfiles.zoneDialog");
	const regionName = useRegionName();
	const [draft, setDraft] = React.useState(zone);
	const [pickedRegion, setRegion] = React.useState("");
	const region = pickedRegion || (regionCodes[0] ?? DEFAULT_REGION_CODE);
	const [county, setCounty] = React.useState("");
	const [town, setTown] = React.useState("");
	const [overlap, setOverlap] = React.useState(false);

	React.useEffect(() => {
		if (!open) return;
		setDraft(zone);
		setRegion("");
		setCounty("");
		setTown("");
		setOverlap(false);
	}, [open, zone]);

	const update = (patch: Partial<ZoneDraft>) =>
		setDraft((prev) => ({ ...prev, ...patch }));
	const problems = zoneProblems(draft);
	const conflict = membersConflict(draft.members, otherMembers);
	const error = (field: ZoneField): string | undefined => serverErrors[field];

	const addMember = () => {
		const member = memberOf(region, county, town);
		if (overlapsAny(member, [...otherMembers, ...draft.members])) {
			setOverlap(true);
			return;
		}
		setOverlap(false);
		update({ members: [...draft.members, member] });
		setCounty("");
		setTown("");
	};

	const regionItems = (regionCodes.length > 0 ? regionCodes : [region]).map(
		(code) => ({
			value: code,
			label: regionName(code),
		}),
	);
	const updateRate = (optionId: string, patch: Partial<RateDraft>) =>
		update({
			rates: draft.rates.map((r) =>
				r.optionId === optionId ? { ...r, ...patch } : r,
			),
		});
	const toggleOption = (optionId: string, on: boolean) => {
		if (!on) {
			update({ rates: draft.rates.filter((r) => r.optionId !== optionId) });
			return;
		}
		const order = options.map((o) => o.optionId);
		update({
			rates: [...draft.rates, blankRate(optionId)].sort(
				(a, b) => order.indexOf(a.optionId) - order.indexOf(b.optionId),
			),
		});
	};

	return (
		<Dialog
			open={open}
			onClose={onClose}
			title={t("title")}
			size="lg"
			footer={
				<>
					<Button variant="bordered" color="default" onClick={onClose}>
						{t("cancel")}
					</Button>
					<Button
						disabled={problems.length > 0 || conflict}
						onClick={() => onSave({ ...draft, name: draft.name.trim() })}
					>
						{t("save")}
					</Button>
				</>
			}
		>
			<div className="flex flex-col gap-5">
				{draft.isRestOfWorld ? null : (
					<>
						<Input
							id="zone-name"
							label={t("name")}
							value={draft.name}
							onChange={(event) => update({ name: event.target.value })}
							isInvalid={Boolean(error("name"))}
							errorMessage={error("name")}
						/>
						<fieldset className="m-0 flex flex-col gap-3 border-0 p-0">
							<legend className="mb-2 text-sm font-bold">
								{t("destinations")}
							</legend>
							<div className="grid grid-cols-1 gap-3 min-[640px]:grid-cols-3">
								<Dropdown
									label={t("country")}
									variant="bordered"
									value={region}
									onChange={(value) => {
										setRegion(value);
										setCounty("");
										setTown("");
									}}
									items={regionItems}
								/>
								{hasRegionDataset(region) ? (
									<AddressFields
										regionCode={region}
										administrativeArea={county}
										locality={town}
										onChange={(next) => {
											setCounty(next.administrativeArea);
											setTown(next.locality);
										}}
										required={false}
										administrativeAreaLabel={t("county")}
										localityLabel={t("town")}
									/>
								) : null}
							</div>
							<div>
								<Button
									type="button"
									variant="bordered"
									color="default"
									onClick={addMember}
								>
									{t("addDestination")}
								</Button>
							</div>
							{overlap || conflict ? <p role="alert">{t("overlap")}</p> : null}
							{error("members") ? <p role="alert">{error("members")}</p> : null}
							{draft.members.length > 0 ? (
								<ul className="m-0 flex list-none flex-wrap gap-2 p-0">
									{draft.members.map((member) => {
										const label = memberLabel(member, regionName);
										return (
											<li key={memberKey(member)}>
												<Button
													type="button"
													size="sm"
													variant="bordered"
													color="default"
													aria-label={t("removeDestination", { label })}
													onClick={() =>
														update({
															members: draft.members.filter(
																(m) => memberKey(m) !== memberKey(member),
															),
														})
													}
												>
													{label} ×
												</Button>
											</li>
										);
									})}
								</ul>
							) : null}
							<p className="m-0 text-sm">{t("excludeHint")}</p>
						</fieldset>
					</>
				)}
				<fieldset className="m-0 flex flex-col gap-4 border-0 p-0">
					<legend className="mb-2 text-sm font-bold">{t("options")}</legend>
					{error("rates") ? <p role="alert">{error("rates")}</p> : null}
					{options.map((option) => {
						const index = draft.rates.findIndex(
							(r) => r.optionId === option.optionId,
						);
						const rate = draft.rates[index];
						const errors = rate ? rateServerErrors(index) : {};
						return (
							<div key={option.optionId} className="flex flex-col gap-3">
								<strong>{option.name}</strong>
								<label className="flex items-center gap-3">
									<input
										type="checkbox"
										aria-label={t("offerOptionNamed", { name: option.name })}
										checked={rate !== undefined}
										onChange={(event) =>
											toggleOption(option.optionId, event.target.checked)
										}
									/>
									<span>{t("offerOption")}</span>
								</label>
								{rate ? (
									<RateFields
										rate={rate}
										idSuffix={option.optionId}
										onChange={(patch) => updateRate(option.optionId, patch)}
										error={(field) => errors[field]}
									/>
								) : null}
							</div>
						);
					})}
				</fieldset>
			</div>
		</Dialog>
	);
}

function optionalKind(
	ut: ReturnType<typeof useUiText>,
	kind: ShippingRateKind,
): string | undefined {
	const message = sellerShippingRateKind(kind);
	return message === undefined ? undefined : ut(message);
}

function RateFields({
	rate,
	idSuffix,
	onChange,
	error,
}: {
	rate: RateDraft;
	idSuffix: string;
	onChange: (patch: Partial<RateDraft>) => void;
	error: (field: RateField) => string | undefined;
}) {
	const t = useTranslations("sellerShippingProfiles.zoneDialog");
	const ut = useUiText();
	return (
		<div className="flex flex-col gap-3">
			<div
				role="radiogroup"
				aria-label={t("rateKind")}
				className="flex flex-col gap-2"
			>
				{KINDS.map((kind) => (
					<label key={kind} className="flex items-center gap-3">
						<input
							type="radio"
							name={`rate-kind-${idSuffix}`}
							checked={rate.kind === kind}
							onChange={() => onChange({ kind })}
						/>
						<span>{optionalKind(ut, kind)}</span>
					</label>
				))}
			</div>
			<div className="grid grid-cols-1 gap-3 min-[640px]:grid-cols-2">
				<Input
					id={`rate-amount-${idSuffix}`}
					label={t("amount")}
					type="number"
					inputMode="numeric"
					min="0"
					step="1"
					value={rate.amount}
					onChange={(event) => onChange({ amount: event.target.value })}
					isInvalid={Boolean(error("amount"))}
					errorMessage={error("amount")}
				/>
				{chargesAdditionalItems(rate) ? (
					<Input
						id={`rate-additional-amount-${idSuffix}`}
						label={t("additionalItemAmount")}
						type="number"
						inputMode="numeric"
						min="0"
						step="1"
						value={rate.additionalItemAmount}
						onChange={(event) =>
							onChange({ additionalItemAmount: event.target.value })
						}
						isInvalid={Boolean(error("additionalItemAmount"))}
						errorMessage={error("additionalItemAmount")}
					/>
				) : null}
			</div>
			<Input
				id={`rate-threshold-${idSuffix}`}
				label={t("threshold")}
				description={t("thresholdHelp")}
				type="number"
				inputMode="numeric"
				min="1"
				step="1"
				value={rate.threshold}
				onChange={(event) => onChange({ threshold: event.target.value })}
				isInvalid={Boolean(error("threshold"))}
				errorMessage={error("threshold")}
			/>
			<div className="grid grid-cols-2 gap-3">
				<Input
					id={`rate-transit-min-${idSuffix}`}
					label={t("transitDaysMin")}
					type="number"
					inputMode="numeric"
					min="1"
					max="90"
					step="1"
					value={rate.transitDaysMin}
					onChange={(event) => onChange({ transitDaysMin: event.target.value })}
					isInvalid={Boolean(error("transitDays"))}
					errorMessage={error("transitDays")}
				/>
				<Input
					id={`rate-transit-max-${idSuffix}`}
					label={t("transitDaysMax")}
					type="number"
					inputMode="numeric"
					min="1"
					max="90"
					step="1"
					value={rate.transitDaysMax}
					onChange={(event) => onChange({ transitDaysMax: event.target.value })}
				/>
			</div>
		</div>
	);
}
