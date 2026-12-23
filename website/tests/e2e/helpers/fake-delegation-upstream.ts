import type http from "node:http";
import { create, toJsonString } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { GetSessionResponseSchema } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	Capability,
	DelegationStatus,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	GetMyStoreResponseSchema,
	SellerCapability,
	type Store,
	StoreSchema,
	UpdateMyStoreResponseSchema,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";

export const E2E_ADMIN_TOKEN = "e2e.admin.identity";

const GET_DELEGATION_SESSION_PATH =
	"/hawkr.admin.delegation.v1alpha1.DelegationAdminService/GetSession";
const GET_MY_STORE_PATH = "/hawkr.seller.v1alpha1.SellerAppService/GetMyStore";
const UPDATE_MY_STORE_PATH =
	"/hawkr.seller.v1alpha1.SellerAppService/UpdateMyStore";

const SESSION_ID_PATTERN = /^0196a2b0-0000-7000-8000-1000([0-9]{8})$/;

export function delegatedStoreFixture() {
	const digits = String(Math.floor(Math.random() * 1e8)).padStart(8, "0");
	const sessionId = `0196a2b0-0000-7000-8000-1000${digits}`;
	return {
		sessionId,
		storeId: `9${digits}`,
		storeCode: `8${digits}`,
		storeName: `代行店 ${digits}`,
	};
}

const storeNames = new Map<string, string>();

function fixtureOfSession(sessionId: string) {
	const match = SESSION_ID_PATTERN.exec(sessionId);
	if (!match) return null;
	const [, digits] = match;
	const storeId = `9${digits}`;
	return {
		sessionId,
		storeId,
		storeCode: `8${digits}`,
		storeName: storeNames.get(storeId) ?? `代行店 ${digits}`,
	};
}

export function delegatedPublicStore(storeCode: string | undefined) {
	const digits = /^8([0-9]{8})$/.exec(storeCode ?? "")?.[1];
	if (!digits) return null;
	const storeId = `9${digits}`;
	return {
		store: {
			id: storeId,
			storeCode,
			storeName: storeNames.get(storeId) ?? `代行店 ${digits}`,
		},
		stats: { followerCount: 0, reviewCount: 0 },
	};
}

function storeOf(
	fixture: NonNullable<ReturnType<typeof fixtureOfSession>>,
): Store {
	return create(StoreSchema, {
		id: fixture.storeId,
		storeCode: fixture.storeCode,
		storeName: fixture.storeName,
		contactPhone: "02-23456789",
		etag: fixture.storeName,
	});
}

function send(res: http.ServerResponse, status: number, body: string) {
	res.writeHead(status, { "content-type": "application/json" }).end(body);
}

function refuse(res: http.ServerResponse, status: number, code: string) {
	send(res, status, JSON.stringify({ code, message: code }));
}

async function readJson(
	req: http.IncomingMessage,
): Promise<Record<string, unknown>> {
	const chunks: Buffer[] = [];
	for await (const chunk of req) chunks.push(chunk as Buffer);
	return JSON.parse(Buffer.concat(chunks).toString("utf8") || "{}");
}

export function handleDelegation(
	req: http.IncomingMessage,
	res: http.ServerResponse,
	pathname: string,
): boolean {
	const getsSession = pathname.endsWith(GET_DELEGATION_SESSION_PATH);
	const getsStore = pathname.endsWith(GET_MY_STORE_PATH);
	const updatesStore = pathname.endsWith(UPDATE_MY_STORE_PATH);
	if (!getsSession && !getsStore && !updatesStore) return false;
	if (req.headers.authorization !== `Bearer ${E2E_ADMIN_TOKEN}`) {
		refuse(res, 401, "unauthenticated");
		return true;
	}
	void readJson(req).then((body) => {
		const fixture = fixtureOfSession(
			getsSession
				? String(body.sessionId ?? "")
				: String(req.headers["x-delegation-session"] ?? ""),
		);
		if (!fixture) {
			refuse(res, 404, "not_found");
			return;
		}
		if (getsSession) {
			send(
				res,
				200,
				toJsonString(
					GetSessionResponseSchema,
					create(GetSessionResponseSchema, {
						session: {
							id: fixture.sessionId,
							displayCode: "E2E-0001",
							target: {
								storeId: fixture.storeId,
								sellerAccountId: "1",
								storeName: fixture.storeName,
							},
							actor: { adminId: "1", displayName: "e2e admin" },
							capabilities: [
								Capability.STOREFRONT_READ,
								Capability.STOREFRONT_WRITE,
							],
							issueTime: timestampFromDate(new Date()),
							expireTime: timestampFromDate(new Date(Date.now() + 20 * 60_000)),
							status: DelegationStatus.ACTIVE,
						},
					}),
				),
			);
			return;
		}
		if (getsStore) {
			send(
				res,
				200,
				toJsonString(
					GetMyStoreResponseSchema,
					create(GetMyStoreResponseSchema, {
						store: storeOf(fixture),
						capabilities: [
							{
								capability: SellerCapability.STOREFRONT_WRITE,
								active: true,
							},
						],
					}),
				),
			);
			return;
		}
		const update = body.store as { storeName?: string } | undefined;
		if (body.updateMask !== "storeName" || !update?.storeName) {
			refuse(res, 403, "permission_denied");
			return;
		}
		storeNames.set(fixture.storeId, update.storeName);
		send(
			res,
			200,
			toJsonString(
				UpdateMyStoreResponseSchema,
				create(UpdateMyStoreResponseSchema, {
					store: storeOf({ ...fixture, storeName: update.storeName }),
				}),
			),
		);
	});
	return true;
}
