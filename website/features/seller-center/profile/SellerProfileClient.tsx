"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { SellerCapability } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import * as Sentry from "@sentry/nextjs";
import { useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { AddressFields } from "@/components/shared/address/AddressFields";
import UploadLoadingIndicator from "@/components/shared/UploadLoadingIndicator";
import { Input, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import { SellerProfileBranding } from "@/features/seller/components/SellerProfileBranding";
import CloseStoreSection from "@/features/seller-center/profile/CloseStoreSection";
import SellerShareCardPreview from "@/features/seller-center/profile/SellerShareCardPreview";
import { actionErrorText } from "@/lib/connect/error-text";
import { toast } from "@/lib/feedback/toast";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import {
	useInvalidateSellerSelf,
	useSellerSelf,
} from "@/lib/hooks/useSellerSelf";
import { useVersionConflict } from "@/lib/hooks/useVersionConflict";
import { useDefaultErrorText, useErrorRefText } from "@/lib/i18n/ui-text";
import { fetchProfile } from "@/lib/profile/repo";
import { queryKeys } from "@/lib/query/keys";
import { SELLER_COUNTRY_REGION_CODE } from "@/lib/seller/seller-region";
import { hasCapability, storeImageUrls } from "@/lib/seller/store";
import {
	hasStoreContactErrors,
	type StoreContactErrors,
	storeContactErrorText,
	storeContactServerErrors,
} from "@/lib/seller/store-contact";
import {
	type StoreForm,
	storeFormAddressError,
	storeFormChanges,
	storeFormContactErrors,
	storeFormOf,
	townLocation,
} from "@/lib/seller/store-form";
import {
	CONTACT_NAME_MAX_LENGTH,
	SUPPORT_EMAIL_MAX_LENGTH,
} from "@/lib/seller/validators";
import {
	isValidWebsiteUrl,
	normalizeWebsiteUrl,
} from "@/lib/seller/website-url";
import { useSellerDataScope, useStorefrontRepo } from "@/lib/seller-data/scope";

function formatSaveHint(savedAt: number | null, hasUnsavedChanges: boolean) {
	if (hasUnsavedChanges) return "尚有未儲存的商店資料";
	if (!savedAt) return "修改商店資料後即可儲存";
	const seconds = Math.floor((Date.now() - savedAt) / 1000);
	if (seconds < 60) return "上次儲存：剛剛";
	return `上次儲存：${Math.floor(seconds / 60)} 分鐘前`;
}

export default function SellerProfileClient() {
	const storefrontText = useTranslations("content.storefront");
	const defaults = useDefaultErrorText();
	const refText = useErrorRefText();
	const tError = useTranslations("errors.sellerProfile");
	const {
		data: serverSelf,
		loading: selfLoading,
		error: selfError,
	} = useSellerSelf();
	const invalidateSelf = useInvalidateSellerSelf();
	const scope = useSellerDataScope();
	const storefrontRepo = useStorefrontRepo();
	const t = useTranslations("sellerCenter.storefront");

	const sessionCanWrite = scope.hasCapability(Capability.STOREFRONT_WRITE);
	const canWrite =
		sessionCanWrite &&
		hasCapability(serverSelf, SellerCapability.STOREFRONT_WRITE);
	const showsContact = scope.hasCapability("store.contact");
	const showsAccount = scope.hasCapability("account.profile");
	const identity = useQueryIdentity();
	const serverStore = serverSelf?.store;
	const baseline = React.useMemo(() => storeFormOf(serverStore), [serverStore]);
	const [edits, setEdits] = React.useState<Partial<StoreForm>>({});
	const data: StoreForm = React.useMemo(
		() => ({ ...baseline, ...edits }),
		[baseline, edits],
	);
	const [etag, setEtag] = React.useState<string | null>(null);
	const serverEtag = serverStore?.etag;
	React.useEffect(() => {
		if (serverEtag && etag === null) setEtag(serverEtag);
	}, [serverEtag, etag]);
	const adoptLatestStore = useVersionConflict({
		reload: async () => {
			try {
				return await storefrontRepo.fetchMyStore();
			} finally {
				await invalidateSelf();
			}
		},
		adopt: (latest) => {
			if (latest.store?.etag) setEtag(latest.store.etag);
			return undefined;
		},
		notify: (message) =>
			toast.error(tError("changedElsewhere"), { description: message }),
		notice: tError("conflictReloaded"),
	});
	const [saving, setSaving] = React.useState(false);
	const [uploading, setUploading] = React.useState(false);
	const [savedAt, setSavedAt] = React.useState<number | null>(null);
	const [websiteError, setWebsiteError] = React.useState<string | null>(null);
	const [addressError, setAddressError] = React.useState<string | null>(null);
	const [serverContactErrors, setServerContactErrors] = React.useState<{
		edits: Partial<StoreForm>;
		errors: StoreContactErrors;
	} | null>(null);

	const accountQuery = useQuery({
		queryKey: queryKeys.buyer.profile(identity),
		queryFn: () => fetchProfile({ suppressAuthExpired: true }),
		enabled: showsAccount,
	});
	const account = showsAccount ? (accountQuery.data ?? null) : null;
	const loading = accountQuery.isLoading;

	const [, tick] = React.useReducer((n: number) => n + 1, 0);
	React.useEffect(() => {
		if (!savedAt) return;
		const id = setInterval(tick, 30_000);
		return () => clearInterval(id);
	}, [savedAt]);

	const update = (patch: Partial<StoreForm>) =>
		setEdits((prev) => ({ ...prev, ...patch }));
	const pendingProfileChanges = React.useMemo(
		() => storeFormChanges(data, baseline),
		[data, baseline],
	);
	const localContactErrors = storeFormContactErrors(data);
	const contactErrors: StoreContactErrors =
		serverContactErrors && serverContactErrors.edits === edits
			? {
					nameErr:
						localContactErrors.nameErr ?? serverContactErrors.errors.nameErr,
					mobileErr:
						localContactErrors.mobileErr ??
						serverContactErrors.errors.mobileErr,
					emailErr:
						localContactErrors.emailErr ?? serverContactErrors.errors.emailErr,
				}
			: localContactErrors;
	const nameErr = storeContactErrorText(refText, contactErrors.nameErr);
	const mobileErr = storeContactErrorText(refText, contactErrors.mobileErr);
	const emailErr = storeContactErrorText(refText, contactErrors.emailErr);
	const hasPendingProfileChanges =
		Object.keys(pendingProfileChanges).length > 0;

	const refreshPublicStore = async (): Promise<boolean> => {
		try {
			await scope.revalidatePublicProfile();
			return true;
		} catch (cause) {
			Sentry.captureException(cause);
			return false;
		}
	};

	const handleSubmit = async (e: React.FormEvent) => {
		e.preventDefault();
		if (!canWrite) return;
		if (!serverStore || etag === null || !hasPendingProfileChanges) return;
		const websiteUrl = normalizeWebsiteUrl(data.websiteUrl);
		if (!isValidWebsiteUrl(websiteUrl)) {
			setWebsiteError(tError("websiteInvalid"));
			return;
		}
		setWebsiteError(null);
		if (hasStoreContactErrors(localContactErrors)) return;
		const addressMessage = storeFormAddressError(data);
		if (addressMessage) {
			setAddressError(refText(addressMessage));
			return;
		}
		setAddressError(null);
		const submitted: StoreForm = { ...data, websiteUrl };
		if (data.websiteUrl !== websiteUrl) update({ websiteUrl });
		const changes = storeFormChanges(submitted, baseline);
		setSaving(true);
		try {
			const written = await storefrontRepo.updateMyStore({
				etag,
				...changes,
			});
			if (written.etag) setEtag(written.etag);
			setEdits({});
			setServerContactErrors(null);
			setSavedAt(Date.now());
			await invalidateSelf();
			const refreshed = await refreshPublicStore();
			toast.success("商店資訊已儲存", {
				description: refreshed ? "買家看到的商店頁資料已更新。" : undefined,
			});
		} catch (e2) {
			const failure = submitError(e2, defaults);
			if (failure?.kind === "conflict") {
				await adoptLatestStore();
			} else {
				if (failure?.kind === "fields") {
					setServerContactErrors({
						edits,
						errors: storeContactServerErrors(failure.fields),
					});
				}
				const message =
					failure?.kind === "fields"
						? (failure.message ?? Object.values(failure.fields)[0])
						: failure?.kind === "message"
							? failure.message
							: actionErrorText(e2, defaults);
				toast.error(tError("saveFailed"), { description: message });
			}
		} finally {
			setSaving(false);
		}
	};

	if (loading || selfLoading) {
		return (
			<div className="seller-profile">
				<div className="seller-card seller-profile__loading">載入中…</div>
			</div>
		);
	}

	if (!serverStore) {
		return (
			<div className="seller-profile">
				<div className="seller-card seller-profile__loading">
					<p className="seller-profile__error" role="alert">
						{selfError
							? actionErrorText(selfError, defaults)
							: tError("loadFailed")}
					</p>
				</div>
			</div>
		);
	}

	const images = storeImageUrls(serverStore);
	const location = townLocation(data.locality);

	return (
		<div className="seller-profile">
			<header className="seller-profile__head">
				<div>
					<h1>商店設定</h1>
					<p>編輯顯示在買家眼前的商店名片、簡介與所在地。</p>
				</div>
			</header>

			<form className="seller-profile__form" onSubmit={handleSubmit}>
				{(account?.email || account?.phone) && (
					<section className="seller-card seller-profile__main">
						<div className="seller-card__head">
							<h2>登入資訊</h2>
						</div>

						<div className="seller-profile__fields">
							<div className="seller-profile__grid">
								{account?.email && (
									<Input
										variant="bordered"
										size="lg"
										label="登入 Email"
										value={account.email}
										readOnly
										description="如需變更請聯絡客服"
									/>
								)}
								{account?.phone && (
									<Input
										variant="bordered"
										size="lg"
										label="登入手機"
										value={account.phone}
										readOnly
										description="如需變更請聯絡客服"
									/>
								)}
							</div>
						</div>
					</section>
				)}

				<section className="seller-card seller-profile__main">
					<div className="seller-card__head">
						<h2>商店顯示資訊</h2>
					</div>

					<div className="seller-profile__layout">
						<div className="seller-profile__fields">
							<div className="seller-profile__grid">
								<Input
									variant="bordered"
									size="lg"
									label="商店名稱"
									value={data.storeName}
									onChange={(e) => update({ storeName: e.target.value })}
									readOnly={!canWrite}
									maxLength={40}
								/>
								<Input
									variant="bordered"
									size="lg"
									label="商店電話"
									value={data.contactPhone}
									onChange={(e) => update({ contactPhone: e.target.value })}
									readOnly={!canWrite}
									maxLength={20}
								/>
								{showsContact ? (
									<>
										<Input
											variant="bordered"
											size="lg"
											label="聯絡人姓名"
											value={data.contactName}
											onChange={(e) => update({ contactName: e.target.value })}
											errorMessage={nameErr ?? undefined}
											isInvalid={nameErr !== null}
											readOnly={!canWrite}
											maxLength={CONTACT_NAME_MAX_LENGTH}
										/>
										<Input
											variant="bordered"
											size="lg"
											type="tel"
											inputMode="numeric"
											label="聯絡人手機"
											value={data.contactMobile}
											onChange={(e) =>
												update({
													contactMobile: e.target.value
														.replace(/\D/g, "")
														.slice(0, 10),
												})
											}
											description="09 開頭的 10 碼手機號碼"
											errorMessage={mobileErr ?? undefined}
											isInvalid={mobileErr !== null}
											readOnly={!canWrite}
										/>
										<Input
											className="seller-profile__grid-full"
											variant="bordered"
											size="lg"
											type="email"
											label="客服電子信箱"
											value={data.supportEmail}
											onChange={(e) => update({ supportEmail: e.target.value })}
											errorMessage={emailErr ?? undefined}
											isInvalid={emailErr !== null}
											readOnly={!canWrite}
											maxLength={SUPPORT_EMAIL_MAX_LENGTH}
										/>
									</>
								) : (
									<p className="seller-profile__grid-full text-sm text-foreground-muted">
										{t("contactOwnerOnly")}
									</p>
								)}

								<AddressFields
									regionCode={SELLER_COUNTRY_REGION_CODE}
									administrativeArea={data.countyCode}
									locality={data.locality}
									disabled={!canWrite}
									localityError={addressError ?? undefined}
									onChange={(next) => {
										setAddressError(null);
										update({
											countyCode: next.administrativeArea,
											locality: next.locality,
										});
									}}
								/>
								<Input
									className="seller-profile__grid-full"
									variant="bordered"
									size="lg"
									label="店家地址"
									value={data.addressLine}
									onChange={(e) => update({ addressLine: e.target.value })}
									readOnly={!canWrite}
									maxLength={120}
								/>
								<Input
									className="seller-profile__grid-full"
									variant="bordered"
									size="lg"
									type="url"
									inputMode="url"
									label="官方網站"
									value={data.websiteUrl}
									onChange={(e) => {
										update({ websiteUrl: e.target.value });
										if (websiteError) setWebsiteError(null);
									}}
									onBlur={() => {
										const normalized = normalizeWebsiteUrl(data.websiteUrl);
										if (normalized === "" || isValidWebsiteUrl(normalized)) {
											update({ websiteUrl: normalized });
										}
									}}
									placeholder="https://example.com"
									description="可填寫品牌官網、Facebook 粉絲專頁或其他公開網站"
									errorMessage={websiteError ?? undefined}
									isInvalid={Boolean(websiteError)}
									readOnly={!canWrite}
									maxLength={240}
								/>
								<Input
									className="seller-profile__grid-full"
									variant="bordered"
									size="lg"
									label="得獎紀錄 / 店鋪亮點"
									value={data.prize}
									onChange={(e) => update({ prize: e.target.value })}
									readOnly={!canWrite}
									maxLength={120}
								/>
								<Textarea
									className="seller-profile__grid-full"
									variant="bordered"
									size="lg"
									label="商店介紹"
									value={data.description}
									onChange={(e) => update({ description: e.target.value })}
									minRows={5}
									readOnly={!canWrite}
									maxLength={500}
									placeholder={storefrontText("storeIntroHint")}
								/>
							</div>
						</div>

						<div className="seller-profile__preview-row">
							<SellerProfileBranding
								logoUrl={images.logoUrl}
								coverUrl={images.coverUrl}
								storeName={data.storeName}
								accountId={serverStore.id}
								storeCode={serverStore.storeCode}
								description={data.description}
								city={location.county}
								district={location.town}
								storeEtag={etag ?? serverStore.etag}
								readOnly={!canWrite}
								onSaved={async (written) => {
									if (written.etag) setEtag(written.etag);
									setSavedAt(Date.now());
									await invalidateSelf();
									await refreshPublicStore();
								}}
								onError={async (msg, cause) => {
									if (submitError(cause, defaults).kind === "conflict") {
										await adoptLatestStore(tError("conflictReupload"));
										return;
									}
									toast.error(tError("imageUploadFailed"), {
										description: msg,
									});
								}}
								onUploadingChange={setUploading}
							/>
							<SellerShareCardPreview
								storeId={serverStore.id}
								storeCode={serverStore.storeCode}
								storeName={data.storeName}
								description={data.description}
								prize={data.prize}
								city={location.county}
								district={location.town}
								logoUrl={images.logoUrl}
								coverUrl={images.coverUrl}
							/>
						</div>
					</div>
				</section>

				<div className="seller-profile__save-bar">
					<small className="seller-profile__save-hint">
						{!canWrite
							? sessionCanWrite
								? tError("storeReadOnly")
								: tError("sessionReadOnly")
							: uploading
								? "圖片上傳中，請稍候…"
								: formatSaveHint(savedAt, hasPendingProfileChanges)}
					</small>
					{canWrite && (
						<Button
							type="submit"
							disabled={saving || uploading || !hasPendingProfileChanges}
							isLoading={saving || uploading}
							loadingLabel={uploading ? "上傳商店圖片中…" : "儲存商店資訊中…"}
							loadingIndicator={
								uploading ? <UploadLoadingIndicator size={18} /> : undefined
							}
						>
							儲存商店資訊
						</Button>
					)}
				</div>
			</form>

			{scope.hasCapability("store.close") ? <CloseStoreSection /> : null}
		</div>
	);
}
