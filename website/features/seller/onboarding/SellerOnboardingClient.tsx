"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { AgreementKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { AddressFields } from "@/components/shared/address/AddressFields";
import BrandLogoLoader from "@/components/shared/BrandLogoLoader";
import Link from "@/components/shared/Link";
import { Input, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { AgreementCheckbox } from "@/features/seller/components/AgreementCheckbox";
import { MEASURES_PATH } from "@/features/seller/measures/measureDisplay";
import { trackSellerOnboardingCompleted } from "@/lib/analytics/events";
import { fetchSession, SESSION_UNAVAILABLE } from "@/lib/api/auth";
import { useAuth } from "@/lib/auth/context";
import { sellerWorkspaceRedirect } from "@/lib/auth/post-login-redirect";
import { loginPath } from "@/lib/auth/redirect";
import { actionErrorText } from "@/lib/connect/error-text";
import { useHasMeasures } from "@/lib/hooks/useSellerMeasures";
import { useVersionConflict } from "@/lib/hooks/useVersionConflict";
import { useDefaultErrorText, useErrorRefText } from "@/lib/i18n/ui-text";
import { commitDocumentNavigation } from "@/lib/navigation/document-location";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import {
	AGREEMENT_OUTDATED_NOTICE,
	acceptancesOf,
	agreementUrl,
	isAgreementOutdated,
} from "@/lib/seller/agreements";
import {
	finalizeSellerOnboarding,
	type StoreOpeningNotice,
	storeOpeningGate,
	storeOpeningRefusal,
	storeOpeningRefusalHasAppealLink,
} from "@/lib/seller/onboarding";
import {
	applyStore,
	completeOnboarding,
	fetchMyStore,
	fetchStoreOpening,
	updateMyStore,
} from "@/lib/seller/repo";
import { SELLER_COUNTRY_REGION_CODE } from "@/lib/seller/seller-region";
import {
	isStoreMissing,
	needsOnboarding,
	STORE_STATE_UNKNOWN_MESSAGE,
} from "@/lib/seller/store";
import { storeFormOf, townLocation } from "@/lib/seller/store-form";

type Step = "store" | "done";
type SellerLookupState = "idle" | "checking" | "ready" | "failed";

const SELLER_TERMS_KINDS = [AgreementKind.SELLER_TERMS] as const;

const STORE_EXISTS_NOTICE =
	"店家資料已在其他地方建立，已載入最新版本，你輸入的內容仍保留，請確認後再送出。";

function OnboardingMark() {
	return (
		<span
			role="img"
			aria-label="Hawkr"
			className="mx-auto block size-[88px] shrink-0 overflow-hidden sm:size-[112px]"
		>
			<BrandLogoLoader size="fit" />
		</span>
	);
}

export default function SellerOnboardingClient() {
	const defaults = useDefaultErrorText();
	const refText = useErrorRefText();
	const storefrontText = useTranslations("content.storefront");
	const router = useObservedRouter("seller_onboarding");
	const searchParams = useSearchParams();
	const { status, hasSeller, switchRole, signOut } = useAuth();
	const signedIn = status === "signedIn";
	const hasMeasures = useHasMeasures();

	const [step, setStep] = React.useState<Step>("store");
	const [storeName, setStoreName] = React.useState("");
	const [description, setDescription] = React.useState("");
	const [countyCode, setCountyCode] = React.useState("");
	const [locality, setLocality] = React.useState("");
	const [addressLine, setAddressLine] = React.useState("");

	const [submitting, setSubmitting] = React.useState(false);
	const [pendingAction, setPendingAction] = React.useState<
		"application" | "relogin" | null
	>(null);
	const [error, setError] = React.useState<string | null>(null);
	const [refusal, setRefusal] = React.useState<StoreOpeningNotice | null>(null);
	const [opening, setOpening] = React.useState<
		| { status: "loading" }
		| { status: "failed" }
		| {
				status: "ready";
				blocked: boolean;
				notice: StoreOpeningNotice;
		  }
	>({ status: "loading" });
	const [sellerLookupState, setSellerLookupState] =
		React.useState<SellerLookupState>("idle");
	const sellerOnboardingTrackedRef = React.useRef(false);
	const [termsAccepted, setTermsAccepted] = React.useState(false);
	const [storeExists, setStoreExists] = React.useState(false);

	const redirect = React.useMemo(() => {
		const r = searchParams?.get("redirect") ?? "";
		return sellerWorkspaceRedirect(r);
	}, [searchParams]);

	React.useEffect(() => {
		if (status === "unknown" || status === "unavailable") return;
		if (step !== "store") return;
		if (!signedIn) {
			router.replace(
				loginPath({ role: "seller", redirect: "/seller/onboarding" }),
			);
			return;
		}
		if (!hasSeller) return;
		let cancelled = false;
		setSellerLookupState("checking");
		fetchMyStore()
			.then((res) => {
				if (cancelled) return;
				if (res.store?.id && !needsOnboarding(res)) {
					commitDocumentNavigation(redirect, true);
					return;
				}
				setStoreExists(Boolean(res.store?.id));
				setSellerLookupState("ready");
			})
			.catch((cause: unknown) => {
				if (cancelled) return;
				if (isStoreMissing(cause)) {
					setSellerLookupState("ready");
					return;
				}
				setSellerLookupState("failed");
				setError(refText(STORE_STATE_UNKNOWN_MESSAGE));
			});
		return () => {
			cancelled = true;
		};
	}, [status, step, signedIn, hasSeller, redirect, router, refText]);

	React.useEffect(() => {
		if (!signedIn || step !== "store") return;
		if (hasSeller && sellerLookupState !== "ready") return;
		if (storeExists) return;
		let cancelled = false;
		fetchStoreOpening()
			.then((res) => {
				if (cancelled) return;
				const { blocked, refusal, message } = storeOpeningGate(res);
				setOpening({ status: "ready", blocked, notice: { refusal, message } });
			})
			.catch(() => {
				if (!cancelled) setOpening({ status: "failed" });
			});
		return () => {
			cancelled = true;
		};
	}, [signedIn, step, hasSeller, sellerLookupState, storeExists]);

	const finishSellerApplication = async () => {
		await finalizeSellerOnboarding(
			{
				storeName: storeName.trim(),
				acceptedAgreements:
					willApplyStore && termsAccepted
						? acceptancesOf(SELLER_TERMS_KINDS)
						: [],
				description: description.trim() || undefined,
				address: locality
					? {
							administrativeArea: countyCode,
							locality,
							addressLine: addressLine.trim(),
						}
					: undefined,
			},
			{
				applyStore,
				fetchStore: fetchMyStore,
				updateStore: updateMyStore,
				complete: completeOnboarding,
				onCompleted: (sellerProfileAction) => {
					if (sellerOnboardingTrackedRef.current) return;
					sellerOnboardingTrackedRef.current = true;
					trackSellerOnboardingCompleted(sellerProfileAction);
				},
			},
		);
		const id = await fetchSession();
		if (id === null) {
			await signOut(loginPath({ role: "seller", redirect }), true).catch(
				() => {},
			);
			return;
		}
		if (id !== SESSION_UNAVAILABLE && id?.isSeller) {
			switchRole("seller", id);
			commitDocumentNavigation(redirect, true);
			return;
		}
		setStep("done");
	};

	const adoptExistingStore = useVersionConflict({
		reload: fetchMyStore,
		adopt: ({ store }) => {
			if (store?.id) setStoreExists(true);
			const form = storeFormOf(store);
			setStoreName((current) => current || form.storeName);
			setDescription((current) => current || form.description);
			if (!locality && form.locality) {
				setCountyCode(form.countyCode);
				setLocality(form.locality);
				setAddressLine((current) => current || form.addressLine);
			}
			return undefined;
		},
		notify: setError,
		notice: STORE_EXISTS_NOTICE,
	});

	const submitApplication = async () => {
		if (submitting) return;
		setPendingAction("application");
		setSubmitting(true);
		setError(null);
		setRefusal(null);
		try {
			await finishSellerApplication();
		} catch (e) {
			const refused = storeOpeningRefusal(e);
			if (refused) {
				setRefusal(refused);
			} else if (ConnectError.from(e).code === Code.AlreadyExists) {
				await adoptExistingStore();
			} else if (isAgreementOutdated(e)) {
				setTermsAccepted(false);
				setError(refText(AGREEMENT_OUTDATED_NOTICE));
			} else {
				setError(actionErrorText(e, defaults));
			}
		} finally {
			setSubmitting(false);
			setPendingAction(null);
		}
	};

	const reLogin = async () => {
		setPendingAction("relogin");
		setSubmitting(true);
		try {
			await signOut(loginPath({ role: "seller", redirect }), true);
		} catch {
			setSubmitting(false);
			setPendingAction(null);
		}
	};

	const sellerStatusReady =
		signedIn && (!hasSeller || sellerLookupState === "ready");
	const willApplyStore = !storeExists;
	const openingReady = willApplyStore && opening.status === "ready";
	const openingBlocked = openingReady && opening.blocked;
	const openingBlock = openingReady && opening.blocked ? opening.notice : null;
	const openingPending = willApplyStore && opening.status === "loading";
	const visibleRefusal = openingBlock ?? refusal;
	const visibleRefusalMessage = visibleRefusal?.message;
	const termsReady = !willApplyStore || termsAccepted;
	const { county: cityValue, town: districtValue } = townLocation(locality);
	const storeReady =
		storeName.trim().length > 0 &&
		Boolean(cityValue && districtValue && addressLine.trim()) &&
		sellerStatusReady &&
		termsReady &&
		!openingBlocked &&
		!openingPending;

	const submitStore = () => {
		if (!storeReady || submitting) return;
		setError(null);
		void submitApplication();
	};

	return (
		<div
			data-standalone-flow="seller-onboarding"
			className="mx-auto min-h-[100dvh] w-full max-w-[640px] px-4 pb-8 pt-6 sm:px-5 sm:pb-16 sm:pt-12 lg:pt-20"
		>
			<header className="mb-6 text-center sm:mb-8">
				<OnboardingMark />
				<p className="text-[0.8125rem] font-medium tracking-[0.12em] text-hkui-primary dark:text-[var(--theme-text-accent,#f5dea5)]">
					SELLER · 自助開店
				</p>
				<h1 className="mt-2 text-[1.625rem] font-black leading-tight text-[var(--color-home-accent-700,var(--color-ink-500))] sm:text-[1.75rem] dark:text-[var(--hkui-foreground,var(--color-ink-100))]">
					{step === "done" ? "賣場已建立" : "建立你的賣場"}
				</h1>
			</header>

			{step === "store" && hasMeasures && (
				<Card
					as={Link}
					href="/seller/measures"
					isHoverable
					className="mb-4 flex items-center gap-3 p-4 no-underline"
				>
					<AppIcon name="shield-fail" size={24} />
					<span className="flex-1 text-[0.9375rem] font-bold text-[var(--hkui-foreground)]">
						你有措施紀錄，查看與申覆
					</span>
					<AppIcon name="arrow-right" size={16} />
				</Card>
			)}

			<section className="rounded-[28px] border border-white/70 bg-white/90 p-5 shadow-[0_24px_64px_-32px_rgb(var(--color-ink-700-rgb)/0.18)] sm:rounded-[36px] sm:p-10 dark:border-white/10 dark:bg-[rgb(var(--color-ink-900-rgb)/0.92)] dark:shadow-[0_24px_64px_-32px_rgba(0,0,0,0.5)]">
				{step === "store" && (
					<form
						className="flex flex-col gap-4"
						onSubmit={(e) => {
							e.preventDefault();
							void submitStore();
						}}
					>
						<Input
							floatingLabel
							variant="bordered"
							size="lg"
							label="商家名稱"
							value={storeName}
							onChange={(e) => setStoreName(e.target.value)}
							maxLength={40}
							description="顯示在買家眼前的商家名稱，之後可以再改"
						/>
						<div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
							<AddressFields
								regionCode={SELLER_COUNTRY_REGION_CODE}
								administrativeArea={countyCode}
								locality={locality}
								onChange={(next) => {
									setCountyCode(next.administrativeArea);
									setLocality(next.locality);
								}}
							/>
						</div>
						<Input
							floatingLabel
							variant="bordered"
							size="lg"
							label="路名門牌"
							value={addressLine}
							placeholder="例：松仁路 100 號"
							onChange={(e) => setAddressLine(e.target.value)}
						/>
						<Textarea
							variant="bordered"
							size="lg"
							label="商店介紹"
							value={description}
							onChange={(e) => setDescription(e.target.value)}
							minRows={4}
							maxLength={500}
							placeholder={storefrontText("applyIntroPlaceholder")}
						/>
						{willApplyStore && (
							<AgreementCheckbox
								checked={termsAccepted}
								disabled={submitting}
								onChange={setTermsAccepted}
								before="我已閱讀並同意"
								linkText="Hawkr 賣家契約"
								href={agreementUrl(AgreementKind.SELLER_TERMS)}
							/>
						)}
						<Button
							type="submit"
							disabled={!storeReady || submitting}
							isLoading={submitting && pendingAction === "application"}
							loadingLabel="正在建立賣場…"
						>
							{hasSeller && sellerLookupState === "checking"
								? "確認商店狀態…"
								: "建立賣場"}
						</Button>
					</form>
				)}

				{step === "done" && (
					<div className="flex flex-col items-center gap-4 text-center">
						<span
							aria-hidden
							className="flex h-14 w-14 items-center justify-center rounded-full bg-hkui-primary-50 text-hkui-primary dark:bg-white/10 dark:text-hk-ink-200"
						>
							<AppIcon name="check" size={28} fill />
						</span>
						<p className="text-[1.0625rem] font-bold">
							「{storeName.trim()}」已建立
						</p>
						<p className="max-w-[36ch] text-[0.875rem] leading-relaxed text-black/60 dark:text-white/60">
							賣場資料已建立。商品正式販售前，仍需完成適用的認證、收款、物流與商品設定；重新登入後可繼續處理。
						</p>
						<Button
							type="button"
							onClick={reLogin}
							disabled={submitting}
							isLoading={submitting && pendingAction === "relogin"}
							loadingLabel="準備重新登入…"
						>
							重新登入，進入賣家中心
						</Button>
					</div>
				)}

				{error && (
					<p
						className="mt-4 text-[0.8125rem] text-[var(--hkui-danger,#d4380d)] dark:text-[#f08c6c]"
						role="alert"
					>
						{error}
					</p>
				)}
				{visibleRefusal && visibleRefusalMessage && (
					<div
						className="mt-4 text-[0.8125rem] text-[var(--hkui-danger,#d4380d)] dark:text-[#f08c6c]"
						role="alert"
					>
						<p>{visibleRefusalMessage}</p>
						{storeOpeningRefusalHasAppealLink(visibleRefusal.refusal) && (
							<Link
								href={MEASURES_PATH}
								className="mt-1 inline-block underline"
							>
								措施與申覆
							</Link>
						)}
					</div>
				)}
			</section>
		</div>
	);
}
