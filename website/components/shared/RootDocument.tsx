import type { Viewport } from "next";
import { Suspense } from "react";
import { ViewTransitions } from "@/components/shared/view-transitions";
import "@/styles/globals.css";
import "@/styles/components/product-modal.css";
import "@/styles/components/ui-kit.css";
import "@/styles/components/input-field-fx.css";
import JsonLd from "@/components/seo/JsonLd";
import AccountSuspensionBanner from "@/components/shared/AccountSuspensionBanner";
import AppProviders from "@/components/shared/AppProviders";
import CartSnackbar from "@/components/shared/CartSnackbar";
import DevRoleSwitcherSlot from "@/components/shared/DevRoleSwitcherSlot";
import FooterCategoryColumns from "@/components/shared/FooterCategoryColumns";
import { UIProvider } from "@/components/shared/HeroUIProvider";
import InitialPageLoader from "@/components/shared/InitialPageLoader";
import MainTabPending from "@/components/shared/MainTabPending";
import MobileBottomNav from "@/components/shared/MobileBottomNav";
import NotificationToastBridge from "@/components/shared/NotificationToastBridge";
import PageTransition from "@/components/shared/PageTransition";
import ProductQuickViewPendingBridge from "@/components/shared/ProductQuickViewPendingBridge";
import RoleAwareFooter from "@/components/shared/RoleAwareFooter";
import RoleAwareNavbar from "@/components/shared/RoleAwareNavbar";
import SellerWorkspaceLock from "@/components/shared/SellerWorkspaceLock";
import ChatDrawer from "@/features/messages/components/ChatDrawer";
import Analytics from "@/lib/analytics/Analytics";
import { AuthProvider } from "@/lib/auth/context";
import { verifySession } from "@/lib/auth/dal";
import { ChatUnreadProvider } from "@/lib/chat/unread-context";
import { DEV_OVERLAYS_ENABLED } from "@/lib/config/env";
import { openhuninn } from "@/lib/fonts/openhuninn";
import { roboto } from "@/lib/fonts/roboto";
import { type AppLocale, messagesFor } from "@/lib/intl/config";
import { withLocale } from "@/lib/intl/paths";
import { INITIAL_LOADER_WATCHDOG_SCRIPT } from "@/lib/loading/initial-loader-watchdog";
import { INITIAL_PUBLIC_CONTENT_SCRIPT } from "@/lib/loading/initial-public-content";
import { STALE_CHUNK_RELOAD_BOOT_SCRIPT } from "@/lib/loading/stale-chunk-reload";
import { NotificationToastProvider } from "@/lib/notifications/toast-context";
import { NotificationUnreadProvider } from "@/lib/notifications/unread-context";
import { organizationSchema, webSiteSchema } from "@/lib/seo/jsonld";
import { THEME_BOOT_SCRIPT } from "@/lib/theme/context";
import { TEXT_SCALE_BOOT_SCRIPT } from "@/lib/theme/text-scale";

export const rootViewport: Viewport = {
	width: "device-width",
	initialScale: 1,
	interactiveWidget: "resizes-content",
};

export default function RootDocument({
	locale,
	children,
}: {
	locale: AppLocale;
	children: React.ReactNode;
}) {
	const session = verifySession();
	return (
		<html
			lang={locale}
			className={`${roboto.variable} ${openhuninn.variable} initial-loader-active`}
			data-scroll-behavior="smooth"
			suppressHydrationWarning
		>
			<head>
				<JsonLd data={[organizationSchema(locale), webSiteSchema(locale)]} />
			</head>
			<body>
				<script
					id="hk-theme-boot"
					// biome-ignore lint/security/noDangerouslySetInnerHtml: trusted boot script
					dangerouslySetInnerHTML={{ __html: THEME_BOOT_SCRIPT }}
				/>

				<script
					id="hk-text-scale-boot"
					// biome-ignore lint/security/noDangerouslySetInnerHtml: trusted boot script
					dangerouslySetInnerHTML={{ __html: TEXT_SCALE_BOOT_SCRIPT }}
				/>
				<script
					id="hk-initial-loader-watchdog"
					// biome-ignore lint/security/noDangerouslySetInnerHtml: trusted watchdog
					dangerouslySetInnerHTML={{
						__html:
							INITIAL_LOADER_WATCHDOG_SCRIPT + INITIAL_PUBLIC_CONTENT_SCRIPT,
					}}
				/>
				<script
					id="hk-stale-chunk-reload-boot"
					// biome-ignore lint/security/noDangerouslySetInnerHtml: trusted boot script
					dangerouslySetInnerHTML={{
						__html: STALE_CHUNK_RELOAD_BOOT_SCRIPT,
					}}
				/>

				<script
					id="hk-image-drag-guard"
					// biome-ignore lint/security/noDangerouslySetInnerHtml: trusted boot script
					dangerouslySetInnerHTML={{
						__html:
							"document.addEventListener('dragstart',function(e){if(e.target&&e.target.tagName==='IMG')e.preventDefault()},true)",
					}}
				/>

				<ViewTransitions>
					<ProductQuickViewPendingBridge />
					<InitialPageLoader />

					<svg
						style={{
							position: "absolute",
							width: 0,
							height: 0,
							pointerEvents: "none",
						}}
						aria-hidden="true"
					>
						<defs>
							<filter id="frosted-noise">
								<feTurbulence
									type="fractalNoise"
									baseFrequency="0.65"
									numOctaves={3}
									stitchTiles="stitch"
									result="noise"
								/>
								<feColorMatrix
									type="saturate"
									values="0"
									in="noise"
									result="grayNoise"
								/>
								<feBlend in="SourceGraphic" in2="grayNoise" mode="multiply" />
							</filter>
						</defs>
					</svg>

					<AppProviders locale={locale} messages={messagesFor(locale)}>
						<AuthProvider session={session}>
							<Analytics />
							<NotificationUnreadProvider>
								<ChatUnreadProvider>
									<NotificationToastProvider>
										<UIProvider>
											<Suspense fallback={null}>
												<SellerWorkspaceLock />
											</Suspense>
											<div className="page-wrapper">
												<Suspense
													fallback={
														<div
															className="root-nav-layout-reservation"
															aria-hidden="true"
														/>
													}
												>
													<RoleAwareNavbar />
												</Suspense>
												<AccountSuspensionBanner />
												<main className="page-content">
													<Suspense fallback={null}>
														<PageTransition controllerOnly />
														<MainTabPending />
													</Suspense>
													<div className="page-transition">{children}</div>
												</main>
												<Suspense fallback={null}>
													<MobileBottomNav />
												</Suspense>
												<Suspense fallback={null}>
													<RoleAwareFooter
														categoryColumns={<FooterCategoryColumns />}
													/>
												</Suspense>
											</div>

											{DEV_OVERLAYS_ENABLED && (
												<Suspense fallback={null}>
													<DevRoleSwitcherSlot />
												</Suspense>
											)}
											<CartSnackbar />

											<Suspense fallback={null}>
												<ChatDrawer />
											</Suspense>

											<NotificationToastBridge />
										</UIProvider>
									</NotificationToastProvider>
								</ChatUnreadProvider>
							</NotificationUnreadProvider>
						</AuthProvider>
					</AppProviders>
				</ViewTransitions>
			</body>
		</html>
	);
}
