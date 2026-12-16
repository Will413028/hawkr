import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	Code,
	ConnectError,
	createClient,
	createContextValues,
} from "@connectrpc/connect";
import {
	type Account,
	DeleteAccountResponse_DeletionState,
	type GetSessionResponse,
	IdentityAppService,
	LoginProvider as ProtoLoginProvider,
	Role,
} from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import {
	authedTransport,
	SUPPRESS_AUTH_EXPIRED,
	type TransportOptions,
} from "@/lib/connect/transport";
import type { Identity } from "../auth/storage";
import { imageUri } from "../media/image";

export const SESSION_UNAVAILABLE = Symbol("session-unavailable");
export type SessionResult = Identity | null | typeof SESSION_UNAVAILABLE;

export type LoginProvider = "google" | "line";

function identityApp(options?: TransportOptions) {
	return createClient(IdentityAppService, authedTransport(options));
}

function toIdentity(account: Account, res: GetSessionResponse): Identity {
	const suspension = res.suspension;
	return {
		accountId: account.id,
		isSeller: account.roles.includes(Role.SELLER),
		nickname: res.displayName || undefined,
		avatarKey: imageUri(res.avatar, "avatar"),
		...(suspension
			? {
					suspension: {
						suspendedAt: suspension.suspendedAt
							? timestampDate(suspension.suspendedAt).toISOString()
							: undefined,
						category: suspension.category,
						reason: suspension.reason,
					},
				}
			: {}),
	};
}

function suppressAuthExpired() {
	return createContextValues().set(SUPPRESS_AUTH_EXPIRED, true);
}

export interface FetchSessionOptions extends TransportOptions {
	signal?: AbortSignal;
}

export async function fetchSession(
	options: FetchSessionOptions = {},
): Promise<SessionResult> {
	const { signal, ...transportOptions } = options;
	let res: GetSessionResponse;
	try {
		res = await identityApp(transportOptions).getSession(
			{},
			{ contextValues: suppressAuthExpired(), signal },
		);
	} catch (e) {
		const err = ConnectError.from(e);
		if (err.code === Code.Unauthenticated) return null;
		return SESSION_UNAVAILABLE;
	}
	if (!res.account?.id) {
		return SESSION_UNAVAILABLE;
	}
	return toIdentity(res.account, res);
}

export class LogoutRevokeFailedError extends Error {
	public reason: "server" | "network";
	constructor(
		reason: "server" | "network",
		message = `logout revoke failed (${reason})`,
	) {
		super(message);
		this.name = "LogoutRevokeFailedError";
		this.reason = reason;
	}
}

export async function logout(): Promise<void> {
	try {
		await identityApp().signOut({}, { contextValues: suppressAuthExpired() });
	} catch (error) {
		const err = ConnectError.from(error);
		if (err.code === Code.Unauthenticated) return;
		if (!NO_RESPONSE_CODES.has(err.code)) {
			throw new LogoutRevokeFailedError("server");
		}
		const message = err.rawMessage;
		void import("@sentry/nextjs")
			.then((Sentry) => {
				Sentry.captureMessage?.("logout revoke failed (network)", {
					level: "warning",
					fingerprint: ["logout-revoke-network-failure"],
					extra: { message: message.slice(0, 200) },
				});
			})
			.catch(() => {});
		throw new LogoutRevokeFailedError("network");
	}
}

export async function fetchLinkedProviders(): Promise<LoginProvider[]> {
	const res = await identityApp().listLinkedIdentities({});
	const linked = new Set<LoginProvider>();
	for (const identity of res.identities) {
		if (identity.provider === ProtoLoginProvider.GOOGLE) linked.add("google");
		else if (identity.provider === ProtoLoginProvider.LINE) linked.add("line");
	}
	return [...linked];
}

export async function deleteAccount(): Promise<DeleteAccountResponse_DeletionState> {
	try {
		const res = await identityApp().deleteAccount({});
		return res.state;
	} catch (e) {
		if (!NO_RESPONSE_CODES.has(ConnectError.from(e).code)) throw e;
		if ((await fetchSession()) === null) {
			return DeleteAccountResponse_DeletionState.DELETED;
		}
		throw e;
	}
}

const NO_RESPONSE_CODES: ReadonlySet<Code> = new Set([
	Code.Unavailable,
	Code.DeadlineExceeded,
	Code.Unknown,
]);
