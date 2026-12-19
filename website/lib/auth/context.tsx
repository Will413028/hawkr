"use client";

import * as Sentry from "@sentry/nextjs";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { toast } from "@/lib/feedback/toast";
import { useHydrationSafeClientRender } from "@/lib/hooks/useHydrationSafeClientRender";
import { stripLocale } from "@/lib/intl/paths";
import { commitDocumentNavigation } from "@/lib/navigation/document-location";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import {
	logout as apiLogout,
	fetchSession,
	LogoutRevokeFailedError,
	SESSION_UNAVAILABLE,
} from "../api/auth";
import { ACCOUNT_SUSPENDED_EVENT, AUTH_EXPIRED_EVENT } from "../api/client";
import {
	canUsePerspective,
	effectiveActiveRole,
	getStoredActiveRole,
	type RoleSlot,
	setStoredActiveRole,
} from "./active-role";
import {
	openSessionChannel,
	peerAction,
	reduceStorageEvent,
	type SessionChannel,
} from "./cross-tab-sync";
import { syncLocalPrivateState } from "./local-private-state";
import {
	type AuthStatus,
	SESSION_RETRY_BACKOFF_MS,
	type SessionState,
} from "./session-state";
import type { Identity } from "./storage";
import {
	shouldTeardownPrivateCache,
	teardownPrivateCache as teardownPrivateCacheOp,
} from "./teardown";
import { ZoneMountRegistryContext } from "./zone-context";

const VOLUNTARY_LOGOUT_WINDOW_MS = 15_000;
let lastVoluntaryLogoutAt = 0;
function markVoluntaryLogout() {
	lastVoluntaryLogoutAt = Date.now();
}
function withinVoluntaryLogout() {
	return Date.now() - lastVoluntaryLogoutAt <= VOLUNTARY_LOGOUT_WINDOW_MS;
}

function templatePath(path: string | undefined): string {
	if (!path) return "unknown";
	return (path.split("?")[0] ?? "")
		.split("/")
		.map((segment) => (/\d/.test(segment) ? ":id" : segment))
		.join("/");
}

type AuthIdentityState =
	| { status: "signedIn"; identity: Identity }
	| { status: Exclude<AuthStatus, "signedIn">; identity: null };

type AuthContextValue = AuthIdentityState & {
	hasSeller: boolean;
	activeRole: RoleSlot | null;

	switchRole: (next: RoleSlot, confirmed?: Identity) => boolean;
	startSellerOnboarding: (redirect?: string) => void;

	signOut: (to?: string, replace?: boolean) => Promise<void>;
};

const AuthContext = React.createContext<AuthContextValue | null>(null);

function resolveActiveRole(identity: Identity | null): RoleSlot | null {
	if (!identity) {
		setStoredActiveRole(null);
		return null;
	}
	const storedRole = getStoredActiveRole();
	const active = effectiveActiveRole(identity, storedRole);
	if (active !== storedRole) setStoredActiveRole(active);
	return active;
}

export function AuthProvider({
	session,
	children,
}: {
	session: Promise<SessionState>;
	children: React.ReactNode;
}) {
	const router = useObservedRouter("auth_context");
	const queryClient = useQueryClient();
	const routerRef = React.useRef(router);
	routerRef.current = router;
	const refreshFromServer = React.useCallback(() => {
		routerRef.current.refresh();
	}, []);
	const [serverSession, setServerSession] = React.useState<SessionState | null>(
		null,
	);
	const leaving = React.useRef(false);
	const suspensionRefreshPending = React.useRef(false);
	React.useEffect(() => {
		let live = true;
		const adopt = (next: SessionState) => {
			suspensionRefreshPending.current = false;
			if (!live || leaving.current) return;
			setServerSession((current) =>
				next.status === "unavailable" && current ? current : next,
			);
		};
		session.then(adopt, () => adopt({ status: "unavailable" }));
		return () => {
			live = false;
		};
	}, [session]);
	const identity: Identity | null =
		serverSession?.status === "signedIn" ? serverSession.identity : null;
	const latestIdentity = React.useRef(identity);
	latestIdentity.current = identity;
	const [storedActive, setActive] = React.useState<RoleSlot | null>(null);
	const active = identity
		? (storedActive ?? effectiveActiveRole(identity, null))
		: null;
	const status: AuthStatus = serverSession?.status ?? "unknown";
	const identityState = React.useMemo<AuthIdentityState>(
		() =>
			serverSession?.status === "signedIn"
				? { status: "signedIn", identity: serverSession.identity }
				: {
						status: serverSession?.status ?? "unknown",
						identity: null,
					},
		[serverSession],
	);
	const previousAccountId = React.useRef<string | undefined>(undefined);
	const statusRef = React.useRef(status);
	statusRef.current = status;
	const mountedZones = React.useRef(0);
	const signingOut = React.useRef<Promise<void> | undefined>(undefined);
	const tAuth = useTranslations("auth");
	const endingSession = React.useRef(false);

	const teardownPrivateCache = React.useCallback(
		() => teardownPrivateCacheOp(queryClient),
		[queryClient],
	);

	const leaveDocument = React.useCallback(
		async (to: string | null, replace: boolean, onCancelled?: () => void) => {
			leaving.current = true;
			const onBeforeUnload = (event: BeforeUnloadEvent) => {
				if (!event.defaultPrevented) return;
				setTimeout(() => {
					leaving.current = false;
					onCancelled?.();
				}, 0);
			};
			window.addEventListener("beforeunload", onBeforeUnload, { once: true });
			try {
				await teardownPrivateCache();
			} catch {}
			if (to === null) window.location.reload();
			else commitDocumentNavigation(to, replace);
		},
		[teardownPrivateCache],
	);

	React.useEffect(() => {
		if (status !== "unavailable") return;
		let cancelled = false;
		let inFlight = false;
		let timer: ReturnType<typeof setTimeout> | undefined;
		const ask = async (): Promise<boolean> => {
			if (inFlight) return true;
			inFlight = true;
			try {
				let result: Awaited<ReturnType<typeof fetchSession>>;
				try {
					result = await fetchSession();
				} catch {
					result = SESSION_UNAVAILABLE;
				}
				if (cancelled) return false;
				if (result !== SESSION_UNAVAILABLE) refreshFromServer();
				return true;
			} finally {
				inFlight = false;
			}
		};
		const schedule = (attempt: number) => {
			const delay = SESSION_RETRY_BACKOFF_MS[attempt];
			if (delay === undefined) return;
			timer = setTimeout(async () => {
				if (await ask()) schedule(attempt + 1);
			}, delay);
		};
		const onOnline = () => void ask();
		const onVisibility = () => {
			if (document.visibilityState === "visible") void ask();
		};
		window.addEventListener("online", onOnline);
		document.addEventListener("visibilitychange", onVisibility);
		schedule(0);
		return () => {
			cancelled = true;
			if (timer) clearTimeout(timer);
			window.removeEventListener("online", onOnline);
			document.removeEventListener("visibilitychange", onVisibility);
		};
	}, [status, refreshFromServer]);

	React.useEffect(() => {
		if (status !== "signedIn" && status !== "guest") return;
		const nextAccountId = identity?.accountId;
		const previous = previousAccountId.current;
		syncLocalPrivateState(nextAccountId ?? null);
		setActive(resolveActiveRole(identity));
		previousAccountId.current = nextAccountId;
		if (shouldTeardownPrivateCache(previous, nextAccountId)) {
			void teardownPrivateCache();
		}
		if (
			previous !== undefined &&
			nextAccountId === undefined &&
			stripLocale(window.location.pathname) !== "/"
		) {
			commitDocumentNavigation("/", true);
		}
	}, [status, identity, teardownPrivateCache]);

	React.useEffect(() => {
		const onExpired = async (event: Event) => {
			if (endingSession.current) return;
			endingSession.current = true;
			try {
				const detail = (event as CustomEvent<{ path?: string }>).detail;
				if (!withinVoluntaryLogout()) {
					Sentry.captureMessage("involuntary logout", {
						level: "warning",
						fingerprint: ["involuntary-logout"],
						tags: { trigger_path: templatePath(detail?.path) },
					});
				}
				if (statusRef.current !== "signedIn" && mountedZones.current === 0) {
					return;
				}
				await leaveDocument("/", true);
			} catch {
				return;
			} finally {
				endingSession.current = false;
			}
		};
		const listener = (event: Event) => void onExpired(event);
		window.addEventListener(AUTH_EXPIRED_EVENT, listener);
		return () => window.removeEventListener(AUTH_EXPIRED_EVENT, listener);
	}, [leaveDocument]);

	React.useEffect(() => {
		const listener = () => {
			if (statusRef.current !== "signedIn") return;
			if (latestIdentity.current?.suspension) return;
			if (suspensionRefreshPending.current) return;
			suspensionRefreshPending.current = true;
			refreshFromServer();
		};
		window.addEventListener(ACCOUNT_SUSPENDED_EVENT, listener);
		return () => window.removeEventListener(ACCOUNT_SUSPENDED_EVENT, listener);
	}, [refreshFromServer]);

	const peerView = React.useRef({ status, accountId: identity?.accountId });
	peerView.current = { status, accountId: identity?.accountId };
	const channelRef = React.useRef<SessionChannel | null>(null);
	const announcedAccount = React.useRef<string | null | undefined>(undefined);
	React.useEffect(() => {
		const channel = openSessionChannel((announcement) => {
			const action = peerAction(announcement, peerView.current);
			if (action === "refresh") refreshFromServer();
			if (action === "reload") void leaveDocument(null, true);
		});
		channelRef.current = channel;
		return () => {
			channel?.close();
			channelRef.current = null;
			announcedAccount.current = undefined;
		};
	}, [refreshFromServer, leaveDocument]);
	const announceableAccount =
		status === "signedIn" || status === "guest"
			? (identity?.accountId ?? null)
			: undefined;
	React.useEffect(() => {
		if (announceableAccount === undefined) return;
		if (announcedAccount.current === announceableAccount) return;
		announcedAccount.current = announceableAccount;
		channelRef.current?.announce(announceableAccount);
	}, [announceableAccount]);

	React.useEffect(() => {
		const onStorage = (event: StorageEvent) => {
			const role = reduceStorageEvent(event, identity);
			if (role) setActive(role);
		};
		window.addEventListener("storage", onStorage);
		return () => window.removeEventListener("storage", onStorage);
	}, [identity]);

	React.useEffect(() => {
		const onPageShow = (event: PageTransitionEvent) => {
			if (event.persisted && statusRef.current === "signedIn") {
				window.location.reload();
			}
		};
		window.addEventListener("pageshow", onPageShow);
		return () => window.removeEventListener("pageshow", onPageShow);
	}, []);

	const switchRole = React.useCallback(
		(next: RoleSlot, confirmed?: Identity): boolean => {
			const account = confirmed ?? latestIdentity.current;
			if (!account || !canUsePerspective(account, next)) return false;
			setStoredActiveRole(next);
			setActive(next);
			return true;
		},
		[],
	);

	const startSellerOnboarding = React.useCallback(
		(redirect?: string) => {
			const params = new URLSearchParams();
			if (redirect?.startsWith("/") && !redirect.startsWith("//")) {
				params.set("redirect", redirect);
			}
			const qs = params.toString();
			router.push(`/seller/onboarding${qs ? `?${qs}` : ""}`);
		},
		[router],
	);

	const signOut = React.useCallback(
		(to = "/", replace = false): Promise<void> => {
			if (signingOut.current) return signingOut.current;
			markVoluntaryLogout();
			const run = apiLogout().then(
				() =>
					leaveDocument(to, replace, () => {
						signingOut.current = undefined;
						refreshFromServer();
					}),
				(error: unknown) => {
					signingOut.current = undefined;
					toast.error(
						error instanceof LogoutRevokeFailedError &&
							error.reason === "network"
							? tAuth("logoutFailedNetwork")
							: tAuth("logoutFailed"),
					);
					throw error;
				},
			);
			signingOut.current = run;
			return run;
		},
		[leaveDocument, refreshFromServer, tAuth],
	);

	const value = React.useMemo<AuthContextValue>(
		() => ({
			...identityState,
			hasSeller: !!identity && identity.isSeller,
			activeRole: active,
			switchRole,
			startSellerOnboarding,
			signOut,
		}),
		[
			identityState,
			identity,
			active,
			switchRole,
			startSellerOnboarding,
			signOut,
		],
	);

	return (
		<ZoneMountRegistryContext.Provider value={mountedZones}>
			<AuthContext.Provider value={value}>
				<span data-auth-status={status} style={{ display: "none" }} />
				{children}
			</AuthContext.Provider>
		</ZoneMountRegistryContext.Provider>
	);
}

function hydrationAuthValue(value: AuthContextValue): AuthContextValue {
	return {
		...value,
		status: "unknown",
		identity: null,
		hasSeller: false,
		activeRole: null,
	};
}

export function useOptionalAuth(): AuthContextValue | null {
	const value = React.useContext(AuthContext);
	const hydrated = useHydrationSafeClientRender();
	const serverView = React.useMemo(
		() => (value ? hydrationAuthValue(value) : null),
		[value],
	);
	return hydrated ? value : serverView;
}

export function useAuth(): AuthContextValue {
	const ctx = useOptionalAuth();
	if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
	return ctx;
}
