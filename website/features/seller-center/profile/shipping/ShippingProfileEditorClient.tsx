"use client";

import { fieldMessage, submitError } from "@hawkr/api/connect/submit";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { BackLink } from "@/components/shared/BackLink";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { Dropdown } from "@/components/ui/Dropdown";
import { Input } from "@/components/ui/Input";
import { Switch } from "@/components/ui/Switch";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { messagesFor } from "@/lib/intl/config";
import { defaultLocale } from "@/lib/intl/locales";
import { isWholeUnitCurrency } from "@/lib/money/minor-units";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { queryKeys } from "@/lib/query/keys";
import { useShippingProfileRepo } from "@/lib/seller-data/scope";
import { useStoreCurrency } from "@/lib/seller-data/useStoreCurrency";
import type messages from "@/messages/zh-TW.json";
import {
	blankProfile,
	blankRate,
	blankZone,
	draftFromProfile,
	handlingDaysProblem,
	MAX_HANDLING_DAYS,
	type MemberDraft,
	memberLabel,
	type ProfileDraft,
	profileProblem,
	profileServerErrors,
	type RateDraft,
	rateServerErrors,
	rateText,
	toProfileInput,
	withLatestEtag,
	type ZoneDraft,
	zoneFromTemplate,
	zoneServerErrors,
} from "./shippingProfileModel";
import ZoneDialog, { useRegionName } from "./ZoneDialog";

const LIST_HREF = "/seller-center/me/shipping";

const zhMessages = messagesFor(defaultLocale);

type TemplateKey =
	keyof (typeof messages)["sellerShippingProfiles"]["template"];

function isTemplateKey(key: string): key is TemplateKey {
	return Object.hasOwn(zhMessages.sellerShippingProfiles.template, key);
}

export default function ShippingProfileEditorClient({
	profileId,
}: {
	profileId?: string;
}) {
	const t = useTranslations("sellerShippingProfiles");
	const regionName = useRegionName();
	const defaults = useDefaultErrorText();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const router = useObservedRouter("shipping_profile_editor");

	const repo = useShippingProfileRepo();
	const profileQuery = useQuery({
		queryKey: queryKeys.seller.shippingProfile(identity, profileId ?? ""),
		queryFn: () => repo.get(profileId ?? ""),
		enabled: profileId !== undefined,
		staleTime: 0,
	});
	const listQuery = useQuery({
		queryKey: queryKeys.seller.shippingProfiles(identity),
		queryFn: () => repo.list(),
		staleTime: 30_000,
	});
	const optionsQuery = useQuery({
		queryKey: queryKeys.seller.shippingOptions(identity),
		queryFn: () => repo.listOptions(),
		staleTime: 30_000,
	});
	const templateQuery = useQuery({
		queryKey: queryKeys.seller.shippingZoneTemplates(identity),
		queryFn: () => repo.templates(),
		staleTime: 5 * 60_000,
	});

	const storeCurrency = useStoreCurrency();
	const currency = storeCurrency.data;

	const [draft, setDraft] = React.useState<ProfileDraft | null>(null);
	const [dialog, setDialog] = React.useState<ZoneDraft | null>(null);
	const [fieldErrors, setFieldErrors] = React.useState<Record<string, string>>(
		{},
	);
	const [failure, setFailure] = React.useState<string | null>(null);
	const [conflict, setConflict] = React.useState(false);
	const [saving, setSaving] = React.useState(false);
	const [confirmDelete, setConfirmDelete] = React.useState(false);

	React.useEffect(() => {
		if (draft !== null) return;
		if (profileId !== undefined) {
			if (profileQuery.data) setDraft(draftFromProfile(profileQuery.data));
			return;
		}
		const firstOption = optionsQuery.data?.[0];
		if (listQuery.data && firstOption) {
			setDraft(
				blankProfile(
					"",
					t("defaultZoneName"),
					listQuery.data.length === 0,
					firstOption.optionId,
				),
			);
		}
	}, [
		draft,
		profileId,
		profileQuery.data,
		listQuery.data,
		optionsQuery.data,
		t,
	]);

	const loadError =
		profileQuery.error ??
		listQuery.error ??
		optionsQuery.error ??
		storeCurrency.error ??
		(currency !== undefined && !isWholeUnitCurrency(currency)
			? new MoneyError("store currency cannot be edited as whole units")
			: null);
	if (
		draft === null ||
		currency === undefined ||
		optionsQuery.data === undefined ||
		loadError
	) {
		return (
			<SellerPageShell
				title={
					profileId === undefined ? t("editor.titleNew") : t("editor.title")
				}
			>
				{loadError ? (
					<div role="alert">
						<p>{t("loadFailed")}</p>
						<Button
							onClick={() => {
								void profileQuery.refetch();
								void listQuery.refetch();
								void optionsQuery.refetch();
								void storeCurrency.refetch();
							}}
						>
							{t("retry")}
						</Button>
					</div>
				) : (
					<p role="status">{t("loading")}</p>
				)}
			</SellerPageShell>
		);
	}

	const options = optionsQuery.data;
	const optionName = (optionId: string) =>
		options.find((o) => o.optionId === optionId)?.name ?? "";
	const firstOptionId = options[0]?.optionId ?? "";
	const isNew = draft.profileId === "";
	const regularZones = draft.zones.filter((z) => !z.isRestOfWorld);
	const restOfWorld = draft.zones.find((z) => z.isRestOfWorld);
	const usage = profileQuery.data?.productCount ?? 0;
	const otherMembers: MemberDraft[] = draft.zones
		.filter((z) => z.key !== dialog?.key)
		.flatMap((z) => z.members);
	const server = profileServerErrors(fieldErrors);
	const lockedDefault = !isNew && profileQuery.data?.isDefault === true;
	const forcedDefault = isNew && (listQuery.data?.length ?? 0) === 0;

	const update = (patch: Partial<ProfileDraft>) =>
		setDraft((prev) => (prev ? { ...prev, ...patch } : prev));
	const saveZone = (zone: ZoneDraft) => {
		const exists = draft.zones.some((z) => z.key === zone.key);
		update({
			zones: exists
				? draft.zones.map((z) => (z.key === zone.key ? zone : z))
				: [...draft.zones, zone],
		});
		setDialog(null);
	};
	const toggleRestOfWorld = (on: boolean) => {
		if (!on) {
			update({ zones: draft.zones.filter((z) => !z.isRestOfWorld) });
			return;
		}
		setDialog(
			blankZone({ name: t("restOfWorld.zoneName"), isRestOfWorld: true }),
		);
	};

	const rateLine = (rate: RateDraft) =>
		t("zoneCard.rateLine", {
			name: optionName(rate.optionId),
			rate: rateText(rate, currency, {
				perItem: (values) => t("zoneCard.perItem", values),
				flat: (values) => t("zoneCard.flat", values),
				freeAbove: (values) => t("zoneCard.freeAbove", values),
			}),
			min: rate.transitDaysMin,
			max: rate.transitDaysMax,
		});
	const dayItems = Array.from({ length: MAX_HANDLING_DAYS }, (_, index) => ({
		value: String(index + 1),
		label: t("editor.workingDays", { days: index + 1 }),
	}));

	const submit = async () => {
		setFieldErrors({});
		setFailure(null);
		setConflict(false);
		setSaving(true);
		try {
			const input = toProfileInput(draft, currency);
			const saved = isNew ? await repo.create(input) : await repo.update(input);
			queryClient.setQueryData(
				queryKeys.seller.shippingProfile(identity, saved.profileId),
				saved,
			);
			void queryClient.invalidateQueries({
				queryKey: queryKeys.seller.shippingProfiles(identity),
			});
			void queryClient.invalidateQueries({
				queryKey: queryKeys.seller.onboarding(identity),
			});
			router.push(LIST_HREF);
		} catch (error) {
			const result = submitError(
				error,
				defaults,
				isNew
					? SellerAppService.method.createMyShippingProfile
					: SellerAppService.method.updateMyShippingProfile,
			);
			if (result.kind === "fields") {
				setFieldErrors(result.fields);
				setFailure(result.message ?? null);
			} else if (result.kind === "message") setFailure(result.message);
			else await adoptLatest();
		} finally {
			setSaving(false);
		}
	};

	const adoptLatest = async () => {
		setConflict(true);
		if (draft.profileId === "") return;
		try {
			const latest = await repo.get(draft.profileId);
			setDraft((prev) => (prev ? withLatestEtag(prev, latest) : prev));
		} catch (error) {
			const result = submitError(error, defaults);
			if (result.kind === "message") setFailure(result.message);
		}
	};

	const remove = async () => {
		setConfirmDelete(false);
		setFailure(null);
		setSaving(true);
		try {
			await repo.remove(draft.profileId, draft.etag);
			void queryClient.invalidateQueries({
				queryKey: queryKeys.seller.shippingProfiles(identity),
			});
			router.push(LIST_HREF);
		} catch (error) {
			const result = submitError(
				error,
				defaults,
				SellerAppService.method.deleteMyShippingProfile,
			);
			if (result.kind === "conflict") await adoptLatest();
			else setFailure("message" in result ? (result.message ?? null) : null);
		} finally {
			setSaving(false);
		}
	};

	const zoneCard = (zone: ZoneDraft) => {
		const index = draft.zones.findIndex((z) => z.key === zone.key);
		const errors = zoneServerErrors(fieldErrors, index);
		const message = Object.values(errors)[0];
		return (
			<li key={zone.key} className="seller-card space-y-2">
				<div className="flex items-center justify-between gap-3">
					<strong>{zone.name}</strong>
					<span className="flex gap-2">
						<Button
							size="sm"
							variant="bordered"
							color="default"
							onClick={() => setDialog(zone)}
						>
							{t("zoneCard.edit")}
						</Button>
						<Button
							size="sm"
							variant="bordered"
							color="default"
							onClick={() =>
								update({ zones: draft.zones.filter((z) => z.key !== zone.key) })
							}
						>
							{t("zoneCard.remove")}
						</Button>
					</span>
				</div>
				{zone.isRestOfWorld ? (
					<p className="m-0 text-sm">{t("restOfWorld.description")}</p>
				) : (
					<p className="m-0 text-sm">
						{zone.members
							.map((m) => memberLabel(m, regionName))
							.join(t("zoneCard.separator"))}
					</p>
				)}
				<ul className="m-0 flex list-none flex-col gap-1 p-0">
					{zone.rates.map((rate) => (
						<li key={rate.optionId} className="text-sm">
							{rateLine(rate)}
						</li>
					))}
				</ul>
				{message ? <p role="alert">{message}</p> : null}
			</li>
		);
	};

	return (
		<SellerPageShell
			title={isNew ? t("editor.titleNew") : draft.name}
			eyebrow={<BackLink fallbackHref={LIST_HREF}>{t("editor.back")}</BackLink>}
		>
			<div className="seller-card space-y-5">
				<Input
					id="shipping-profile-name"
					label={t("editor.name")}
					value={draft.name}
					onChange={(event) => update({ name: event.target.value })}
					isInvalid={Boolean(server.name)}
					errorMessage={server.name}
				/>
				<Dropdown
					label={t("editor.handlingDays")}
					variant="bordered"
					value={draft.handlingDays}
					onChange={(value) => update({ handlingDays: value })}
					items={dayItems}
					isInvalid={
						handlingDaysProblem(draft.handlingDays) ||
						Boolean(server.handlingDays)
					}
					errorMessage={server.handlingDays}
				/>
				<div className="flex items-center gap-3">
					<Switch
						checked={draft.isDefault}
						onCheckedChange={(checked) => update({ isDefault: checked })}
						ariaLabel={t("editor.makeDefault")}
						disabled={lockedDefault || forcedDefault}
					/>
					<span>{t("editor.makeDefault")}</span>
				</div>
				{server.isDefault ? <p role="alert">{server.isDefault}</p> : null}
			</div>

			<section className="space-y-3">
				<h2 className="m-0 text-base font-bold">{t("editor.zones")}</h2>
				{server.zones ? <p role="alert">{server.zones}</p> : null}
				<ul className="m-0 flex list-none flex-col gap-3 p-0">
					{regularZones.map(zoneCard)}
					{restOfWorld ? zoneCard(restOfWorld) : null}
				</ul>
				<div className="flex flex-wrap items-center gap-3">
					<Button
						variant="bordered"
						color="default"
						onClick={() =>
							setDialog(blankZone({ rates: [blankRate(firstOptionId)] }))
						}
					>
						{t("editor.addZone")}
					</Button>
					{(templateQuery.data?.templates ?? []).map((template) => {
						const name = isTemplateKey(template.key)
							? t(`template.${template.key}`)
							: template.key;
						return (
							<Button
								key={template.key}
								variant="bordered"
								color="default"
								onClick={() =>
									setDialog(zoneFromTemplate(template, name, firstOptionId))
								}
							>
								{t("editor.fromTemplate", {
									name,
								})}
							</Button>
						);
					})}
				</div>
				<div className="flex items-center gap-3">
					<Switch
						checked={restOfWorld !== undefined}
						onCheckedChange={toggleRestOfWorld}
						ariaLabel={t("restOfWorld.label")}
					/>
					<span>{t("restOfWorld.label")}</span>
				</div>
			</section>

			{conflict ? <p role="alert">{t("versionConflict")}</p> : null}
			{failure ? <p role="alert">{failure}</p> : null}
			<div className="flex flex-wrap gap-3">
				<Button
					onClick={() => void submit()}
					disabled={saving || profileProblem(draft)}
					isLoading={saving}
					loadingLabel={t("editor.saving")}
				>
					{t("editor.save")}
				</Button>
				{!isNew && !lockedDefault ? (
					<Button
						variant="bordered"
						color="danger"
						disabled={saving}
						onClick={() => setConfirmDelete(true)}
					>
						{t("editor.delete")}
					</Button>
				) : null}
			</div>

			{dialog ? (
				<ZoneDialog
					open
					zone={dialog}
					options={options}
					regionCodes={templateQuery.data?.enabledRegionCodes ?? []}
					otherMembers={otherMembers}
					serverErrors={zoneServerErrors(
						fieldErrors,
						draft.zones.findIndex((z) => z.key === dialog.key),
					)}
					rateServerErrors={(rateIndex) =>
						rateServerErrors(
							fieldErrors,
							draft.zones.findIndex((z) => z.key === dialog.key),
							rateIndex,
						)
					}
					onSave={saveZone}
					onClose={() => setDialog(null)}
				/>
			) : null}
			<Dialog
				open={confirmDelete}
				onClose={() => setConfirmDelete(false)}
				title={t("editor.deleteTitle")}
				footer={
					<>
						<Button
							variant="bordered"
							color="default"
							onClick={() => setConfirmDelete(false)}
						>
							{t("editor.cancel")}
						</Button>
						<Button color="danger" onClick={() => void remove()}>
							{t("editor.deleteConfirm")}
						</Button>
					</>
				}
			>
				<p className="m-0">
					{usage > 0
						? t("editor.deleteWithProducts", { count: usage })
						: t("editor.deleteBody")}
				</p>
			</Dialog>
			{fieldMessage(fieldErrors, "profile.etag") ? (
				<p role="alert">{fieldMessage(fieldErrors, "profile.etag")}</p>
			) : null}
		</SellerPageShell>
	);
}
