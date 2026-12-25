"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { errorText } from "@hawkr/api/connect/errors";
import {
	OnboardingAction,
	OnboardingReturnDestination,
	type OnboardingTask,
	OnboardingTaskState,
	type PaymentAccount,
	type PayoutStore,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerOnboardingActionButton } from "@hawkr/ui-text/keys";
import dynamic from "next/dynamic";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { formatTaipeiMonthDayTime } from "@/lib/date/taipei";
import {
	useMyPaymentAccount,
	useMyStoreId,
	useRefreshPaymentAccount,
} from "@/lib/hooks/useSellerSelf";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { commitDocumentNavigation } from "@/lib/navigation/document-location";
import { EARNINGS_STORE_PARAM } from "@/lib/seller/earnings-path";
import {
	CONTACT_HREF,
	createPaymentOnboardingSession,
	paymentAccountCopy,
	paymentAccountTone,
} from "@/lib/seller/payment-account";
import {
	type OnboardingStart,
	PAYMENT_PARAM,
	paymentParamOf,
	startOnboarding,
} from "@/lib/seller/payment-onboarding";

const EmbeddedPaymentOnboarding = dynamic(
	() => import("./EmbeddedPaymentOnboarding"),
	{ ssr: false },
);

function formatUpdated(account: PaymentAccount): string | null {
	if (!account.fetchTime) return null;
	return formatTaipeiMonthDayTime(timestampDate(account.fetchTime)) || null;
}

export function PaymentAccountSection({
	platformApproved,
	task,
	summary,
	store,
	viewHref,
}: {
	platformApproved: boolean;

	task: OnboardingTask | undefined;

	summary: {
		loading: boolean;
		error: Error | null;
		refetch: () => unknown;
	};

	store?: PayoutStore;

	viewHref?: string;
}) {
	const t = useTranslations("sellerCenter.earnings.account");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const searchParams = useSearchParams();
	const own = useMyPaymentAccount({
		enabled: platformApproved && !store,
	});
	const ownStoreId = useMyStoreId({ enabled: !store });
	const storeId = store?.storeId ?? ownStoreId;
	const account = store ? (store.paymentAccount ?? null) : own.account;
	const loading = !store && own.loading;
	const loadError = store ? null : own.error;
	const refetch = store ? summary.refetch : own.refetch;
	const [busy, setBusy] = React.useState(false);
	const [confirming, setConfirming] = React.useState(false);
	const [embedded, setEmbedded] = React.useState<Extract<
		OnboardingStart,
		{ kind: "embedded" }
	> | null>(null);
	const [failure, setFailure] = React.useState<{ error: unknown } | null>(null);
	const handledRef = React.useRef(false);

	const refreshPaymentAccount = useRefreshPaymentAccount(store?.storeId);

	const begin = React.useCallback(async () => {
		if (!storeId) return;
		setBusy(true);
		setFailure(null);
		try {
			const started = await startOnboarding({
				createSession: () =>
					store
						? createPaymentOnboardingSession(
								storeId,
								undefined,
								OnboardingReturnDestination.WEBSITE_EARNINGS,
							)
						: createPaymentOnboardingSession(storeId),
			});
			if (started.kind === "redirect") {
				commitDocumentNavigation(started.url);
				return;
			}
			setEmbedded(started);
		} catch (error) {
			setFailure({ error });
		} finally {
			setBusy(false);
		}
	}, [store, storeId]);

	const autoRefreshedRef = React.useRef(false);
	const confirm = React.useCallback(async () => {
		autoRefreshedRef.current = true;
		setConfirming(true);
		setFailure(null);
		try {
			await refreshPaymentAccount();
		} catch {
		} finally {
			setConfirming(false);
		}
	}, [refreshPaymentAccount]);

	const returnedStore = searchParams?.get(EARNINGS_STORE_PARAM) ?? null;
	const returnedForAnother = store
		? returnedStore !== store.storeId
		: returnedStore !== null &&
			storeId !== undefined &&
			returnedStore !== storeId;
	const param = returnedForAnother
		? null
		: paymentParamOf(searchParams?.get(PAYMENT_PARAM) ?? null);
	React.useEffect(() => {
		if (!platformApproved || !param || !storeId || handledRef.current) return;
		handledRef.current = true;
		autoRefreshedRef.current = true;
		window.history.replaceState(
			null,
			"",
			store
				? `${window.location.pathname}?${EARNINGS_STORE_PARAM}=${encodeURIComponent(storeId)}`
				: window.location.pathname,
		);
		if (param === "return") {
			void confirm();
		} else {
			void begin();
		}
	}, [platformApproved, param, store, storeId, confirm, begin]);

	const taskState = task?.state;
	React.useEffect(() => {
		if (
			!platformApproved ||
			!storeId ||
			summary.loading ||
			autoRefreshedRef.current
		) {
			return;
		}
		if (
			param ||
			taskState === OnboardingTaskState.COMPLETED ||
			taskState === OnboardingTaskState.LOCKED
		) {
			return;
		}
		autoRefreshedRef.current = true;
		refreshPaymentAccount().catch(() => {});
	}, [
		platformApproved,
		summary.loading,
		storeId,
		param,
		taskState,
		refreshPaymentAccount,
	]);

	const copy = account ? paymentAccountCopy(ut, account) : null;
	const tone = account ? paymentAccountTone(account.status) : undefined;
	const genericError = defaults(Code.Internal);

	if (summary.loading) {
		return (
			<section className="seller-card" aria-label="收款帳戶">
				<header className="seller-card__head">
					<h2>收款帳戶</h2>
				</header>
				<p>載入中…</p>
			</section>
		);
	}

	if (summary.error && !platformApproved) {
		return (
			<section className="seller-card" aria-label="收款帳戶">
				<header className="seller-card__head">
					<h2>收款帳戶</h2>
				</header>
				<div className="seller-cert__status is-warning" role="alert">
					<p>{errorText(summary.error, defaults)}</p>
					<Button
						variant="bordered"
						size="sm"
						onClick={() => void summary.refetch()}
					>
						重新整理
					</Button>
				</div>
			</section>
		);
	}

	if (!platformApproved) {
		return (
			<section className="seller-card" aria-label="收款帳戶">
				<header className="seller-card__head">
					<h2>收款帳戶</h2>
				</header>
				<div className="seller-cert__status is-neutral">
					<p>平台審核通過後開放設定</p>
				</div>
				{viewHref ? (
					<Button href={viewHref} variant="bordered" size="sm">
						{t("view")}
					</Button>
				) : null}
			</section>
		);
	}

	const actionLabel = task
		? optionalText(ut, sellerOnboardingActionButton(task.action))
		: undefined;

	return (
		<section
			className="seller-card"
			aria-label="收款帳戶"
			aria-busy={confirming}
		>
			<header className="seller-card__head">
				<h2>收款帳戶</h2>
			</header>
			{loading ? (
				<p>載入中…</p>
			) : confirming ? (
				<div className="seller-cert__status is-info" role="status">
					<p>正在確認資料…</p>
				</div>
			) : loadError || (!store && !copy?.badge) ? (
				<div className="seller-cert__status is-warning" role="alert">
					<p>{genericError}</p>
					<Button variant="bordered" size="sm" onClick={() => void refetch()}>
						重新整理
					</Button>
				</div>
			) : (
				<>
					<div className={`seller-cert__status is-${tone ?? "neutral"}`}>
						{copy?.badge ? <strong>{copy.badge}</strong> : null}
						{task?.status?.message ? <p>{task.status.message}</p> : null}
						{copy?.payoutsNote ? <p>{copy.payoutsNote}</p> : null}
					</div>
					{task?.action === OnboardingAction.CONTACT_SUPPORT && actionLabel ? (
						<Button href={CONTACT_HREF} variant="bordered" size="sm">
							{actionLabel}
						</Button>
					) : task?.action === OnboardingAction.START_PAYMENT_ONBOARDING &&
						actionLabel ? (
						<Button
							size="sm"
							isLoading={busy}
							loadingLabel="開啟設定中…"
							disabled={busy || embedded !== null}
							onClick={() => void begin()}
						>
							{store ? t("setUp") : actionLabel}
						</Button>
					) : viewHref ? (
						<Button href={viewHref} variant="bordered" size="sm">
							{t("view")}
						</Button>
					) : null}
					{account && formatUpdated(account) ? (
						<small>上次更新 {formatUpdated(account)}</small>
					) : null}
				</>
			)}
			{failure ? (
				<p className="seller-cert__error" role="alert">
					{errorText(failure.error, defaults)}
				</p>
			) : null}
			{embedded?.provider === "stripe" ? (
				<EmbeddedPaymentOnboarding
					publishableKey={embedded.publishableKey}
					fetchClientSecret={embedded.fetchClientSecret}
					onExit={() => {
						setEmbedded(null);
						void confirm();
					}}
					onLoadError={() =>
						setFailure({
							error: new ConnectError("embedded load", Code.Internal),
						})
					}
				/>
			) : null}
		</section>
	);
}
