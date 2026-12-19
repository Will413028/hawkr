"use client";

import { ShippingRateKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerShippingRateKind } from "@hawkr/ui-text/keys";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { Dropdown } from "@/components/ui/Dropdown";
import { Input } from "@/components/ui/Input";
import { TownFields } from "@/features/account/screens/addresses/TownFields";
import { useUiText } from "@/lib/i18n/ui-text";
import {
	chargesAdditionalItems,
	MAX_HANDLING_DAYS,
	type MemberDraft,
	memberKey,
	memberLabel,
	memberOf,
	membersConflict,
	overlapsAny,
	SHIPPING_REGIONS,
	TAIWAN,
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
	otherMembers,
	serverErrors,
	onSave,
	onClose,
}: {
	open: boolean;
	zone: ZoneDraft;
	otherMembers: readonly MemberDraft[];
	serverErrors: Partial<Record<ZoneField, string>>;
	onSave: (zone: ZoneDraft) => void;
	onClose: () => void;
}) {
	const t = useTranslations("sellerShippingProfiles.zoneDialog");
	const ut = useUiText();
	const regionName = useRegionName();
	const [draft, setDraft] = React.useState(zone);
	const [region, setRegion] = React.useState(TAIWAN);
	const [county, setCounty] = React.useState("");
	const [town, setTown] = React.useState("");
	const [overlap, setOverlap] = React.useState(false);

	React.useEffect(() => {
		if (!open) return;
		setDraft(zone);
		setRegion(TAIWAN);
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

	const regionItems = SHIPPING_REGIONS.map((code) => ({
		value: code,
		label: regionName(code),
	}));
	const dayItems = Array.from({ length: MAX_HANDLING_DAYS }, (_, index) => ({
		value: String(index + 1),
		label: t("workingDays", { days: index + 1 }),
	}));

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
								{region === TAIWAN ? (
									<TownFields
										countyCode={county}
										locality={town}
										onChange={(nextCounty, nextTown) => {
											setCounty(nextCounty);
											setTown(nextTown);
										}}
										required={false}
										countyLabel={t("county")}
										townLabel={t("town")}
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
				<div
					role="radiogroup"
					aria-label={t("rateKind")}
					className="flex flex-col gap-2"
				>
					{KINDS.map((kind) => (
						<label key={kind} className="flex items-center gap-3">
							<input
								type="radio"
								name={`rate-kind-${draft.key}`}
								checked={draft.kind === kind}
								onChange={() => update({ kind })}
							/>
							<span>{optionalKind(ut, kind)}</span>
						</label>
					))}
				</div>
				<div className="grid grid-cols-1 gap-3 min-[640px]:grid-cols-2">
					<Input
						id="zone-amount"
						label={t("amount")}
						type="number"
						inputMode="numeric"
						min="0"
						step="1"
						value={draft.amount}
						onChange={(event) => update({ amount: event.target.value })}
						isInvalid={Boolean(error("amount"))}
						errorMessage={error("amount")}
					/>
					{chargesAdditionalItems(draft) ? (
						<Input
							id="zone-additional-amount"
							label={t("additionalItemAmount")}
							type="number"
							inputMode="numeric"
							min="0"
							step="1"
							value={draft.additionalItemAmount}
							onChange={(event) =>
								update({ additionalItemAmount: event.target.value })
							}
							isInvalid={Boolean(error("additionalItemAmount"))}
							errorMessage={error("additionalItemAmount")}
						/>
					) : null}
				</div>
				<Input
					id="zone-threshold"
					label={t("threshold")}
					description={t("thresholdHelp")}
					type="number"
					inputMode="numeric"
					min="1"
					step="1"
					value={draft.threshold}
					onChange={(event) => update({ threshold: event.target.value })}
					isInvalid={Boolean(error("threshold"))}
					errorMessage={error("threshold")}
				/>
				<Dropdown
					label={t("handlingDays")}
					variant="bordered"
					value={draft.handlingDays}
					onChange={(value) => update({ handlingDays: value })}
					items={dayItems}
					isInvalid={Boolean(error("handlingDays"))}
					errorMessage={error("handlingDays")}
				/>
				<div className="grid grid-cols-2 gap-3">
					<Input
						id="zone-transit-min"
						label={t("transitDaysMin")}
						type="number"
						inputMode="numeric"
						min="1"
						max="90"
						step="1"
						value={draft.transitDaysMin}
						onChange={(event) => update({ transitDaysMin: event.target.value })}
						isInvalid={Boolean(error("transitDays"))}
						errorMessage={error("transitDays")}
					/>
					<Input
						id="zone-transit-max"
						label={t("transitDaysMax")}
						type="number"
						inputMode="numeric"
						min="1"
						max="90"
						step="1"
						value={draft.transitDaysMax}
						onChange={(event) => update({ transitDaysMax: event.target.value })}
					/>
				</div>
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
