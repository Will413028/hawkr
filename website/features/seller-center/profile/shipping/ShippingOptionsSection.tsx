"use client";

import { fieldMessage, submitError } from "@hawkr/api/connect/submit";
import {
	SellerAppService,
	type ShippingOption,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { Input } from "@/components/ui/Input";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { useShippingProfileRepo } from "@/lib/seller-data/scope";
import {
	type OptionZoneRef,
	optionZoneUsage,
	reloadByOptionId,
} from "./shippingProfileModel";

interface Editing {
	option: ShippingOption | null;
	name: string;
}

export default function ShippingOptionsSection() {
	const t = useTranslations("sellerShippingProfiles.options");
	const identity = useQueryIdentity();
	const repo = useShippingProfileRepo();
	const queryClient = useQueryClient();
	const defaults = useDefaultErrorText();
	const query = useQuery({
		queryKey: queryKeys.seller.shippingOptions(identity),
		queryFn: () => repo.listOptions(),
		staleTime: 30_000,
	});
	const profilesQuery = useQuery({
		queryKey: queryKeys.seller.shippingProfiles(identity),
		queryFn: () => repo.list(),
		staleTime: 30_000,
	});
	const [editing, setEditing] = React.useState<Editing | null>(null);
	const [removing, setRemoving] = React.useState<ShippingOption | null>(null);
	const [fieldErrors, setFieldErrors] = React.useState<Record<string, string>>(
		{},
	);
	const [failure, setFailure] = React.useState<string | null>(null);
	const [busy, setBusy] = React.useState(false);
	const [notice, setNotice] = React.useState<string | null>(null);
	const options = query.data ?? [];
	const usage = removing
		? optionZoneUsage(profilesQuery.data ?? [], removing.optionId)
		: { using: [], emptied: [] };
	const blocked = usage.emptied.length > 0;

	const refresh = async () => {
		await queryClient.invalidateQueries({
			queryKey: queryKeys.seller.shippingOptions(identity),
		});
		await queryClient.invalidateQueries({
			queryKey: queryKeys.seller.shippingProfiles(identity),
		});
	};

	const reloadAfterConflict = async (optionId: string) => {
		await queryClient.invalidateQueries({
			queryKey: queryKeys.seller.shippingProfiles(identity),
		});
		const fresh = await queryClient.fetchQuery({
			queryKey: queryKeys.seller.shippingOptions(identity),
			queryFn: () => repo.listOptions(),
			staleTime: 0,
		});
		const latest = reloadByOptionId(fresh, optionId);
		if (latest === undefined) {
			setEditing(null);
			setRemoving(null);
			setFieldErrors({});
			setFailure(null);
			setNotice(t("gone"));
			return;
		}
		setEditing((prev) =>
			prev?.option ? { option: latest, name: prev.name } : prev,
		);
		setRemoving((prev) => (prev ? latest : prev));
		setFailure(t("versionConflict"));
	};

	const close = () => {
		setEditing(null);
		setRemoving(null);
		setFieldErrors({});
		setFailure(null);
	};

	const save = async () => {
		if (editing === null) return;
		setNotice(null);
		setBusy(true);
		setFieldErrors({});
		setFailure(null);
		const creating = editing.option === null;
		try {
			const name = editing.name.trim();
			if (editing.option === null) await repo.createOption({ name });
			else
				await repo.updateOption({
					optionId: editing.option.optionId,
					name,
					etag: editing.option.etag,
				});
			await refresh();
			close();
		} catch (error) {
			const result = submitError(
				error,
				defaults,
				creating
					? SellerAppService.method.createMyShippingOption
					: SellerAppService.method.updateMyShippingOption,
			);
			if (result.kind === "fields") {
				setFieldErrors(result.fields);
				setFailure(result.message ?? null);
			} else if (result.kind === "message") setFailure(result.message);
			else if (editing.option)
				await reloadAfterConflict(editing.option.optionId);
			else await refresh();
		} finally {
			setBusy(false);
		}
	};

	const remove = async () => {
		if (removing === null) return;
		setNotice(null);
		setBusy(true);
		setFailure(null);
		try {
			await repo.removeOption(removing.optionId, removing.etag);
			await refresh();
			close();
		} catch (error) {
			const result = submitError(
				error,
				defaults,
				SellerAppService.method.deleteMyShippingOption,
			);
			if (result.kind === "conflict")
				await reloadAfterConflict(removing.optionId);
			else setFailure("message" in result ? (result.message ?? null) : null);
		} finally {
			setBusy(false);
		}
	};

	return (
		<section className="seller-card space-y-3" aria-label={t("title")}>
			<h2 className="m-0 text-base font-bold">{t("title")}</h2>
			<p className="m-0 text-sm">{t("description")}</p>
			{query.error ? (
				<div role="alert">
					<p>{t("loadFailed")}</p>
					<Button onClick={() => void query.refetch()}>{t("retry")}</Button>
				</div>
			) : null}
			<ul className="m-0 flex list-none flex-col gap-2 p-0">
				{options.map((option) => (
					<li
						key={option.optionId}
						className="flex items-center justify-between gap-3"
					>
						<span>
							<strong>{option.name}</strong>
							<span className="ml-2 text-sm">
								{t("zoneCount", { count: option.zoneCount })}
							</span>
						</span>
						<span className="flex gap-2">
							<Button
								size="sm"
								variant="bordered"
								color="default"
								onClick={() => setEditing({ option, name: option.name })}
							>
								{t("rename")}
							</Button>
							<Button
								size="sm"
								variant="bordered"
								color="default"
								disabled={options.length <= 1}
								onClick={() => setRemoving(option)}
							>
								{t("remove")}
							</Button>
						</span>
					</li>
				))}
			</ul>
			<div>
				<Button
					variant="bordered"
					color="default"
					onClick={() => setEditing({ option: null, name: "" })}
				>
					{t("add")}
				</Button>
			</div>
			<Dialog
				open={editing !== null}
				onClose={close}
				title={editing?.option ? t("renameTitle") : t("addTitle")}
				footer={
					<>
						<Button variant="bordered" color="default" onClick={close}>
							{t("cancel")}
						</Button>
						<Button
							disabled={busy || (editing?.name.trim() ?? "") === ""}
							onClick={() => void save()}
						>
							{t("save")}
						</Button>
					</>
				}
			>
				<Input
					id="shipping-option-name"
					label={t("name")}
					value={editing?.name ?? ""}
					onChange={(event) =>
						setEditing((prev) =>
							prev ? { ...prev, name: event.target.value } : prev,
						)
					}
					isInvalid={Boolean(fieldMessage(fieldErrors, "option.name"))}
					errorMessage={fieldMessage(fieldErrors, "option.name")}
				/>
				{failure ? <p role="alert">{failure}</p> : null}
			</Dialog>
			{notice ? <p role="status">{notice}</p> : null}
			<Dialog
				open={removing !== null}
				onClose={close}
				title={t("removeTitle")}
				footer={
					<>
						<Button variant="bordered" color="default" onClick={close}>
							{blocked ? t("close") : t("cancel")}
						</Button>
						{blocked ? null : (
							<Button
								color="danger"
								disabled={busy}
								onClick={() => void remove()}
							>
								{t("removeConfirm")}
							</Button>
						)}
					</>
				}
			>
				{blocked ? (
					<>
						<p className="m-0">{t("removeBlocked")}</p>
						<ZoneList refs={usage.emptied} />
					</>
				) : usage.using.length > 0 ? (
					<>
						<p className="m-0">{t("removeBodyWithZones")}</p>
						<ZoneList refs={usage.using} />
					</>
				) : (
					<p className="m-0">{t("removeBody")}</p>
				)}
				{failure ? <p role="alert">{failure}</p> : null}
			</Dialog>
		</section>
	);
}

function ZoneList({ refs }: { refs: readonly OptionZoneRef[] }) {
	const t = useTranslations("sellerShippingProfiles.options");
	return (
		<ul className="m-0 mt-2 list-disc pl-5">
			{refs.map((ref) => (
				<li key={`${ref.profileId}:${ref.zoneName}`}>
					{t("zoneRef", { profile: ref.profileName, zone: ref.zoneName })}
				</li>
			))}
		</ul>
	);
}
