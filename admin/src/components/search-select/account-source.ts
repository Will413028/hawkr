"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import {
	type Account,
	IdentityAdminService,
} from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { identityRole } from "@hawkr/ui-text/keys";
import { useQueries, useQuery } from "@tanstack/react-query";
import { AdminError, errorMessage } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";
import type { Choice, SearchResults, SearchSource } from "./types";

const ACCOUNT_PAGE_SIZE = 100;
const ACCOUNT_MAX_PAGES = 10;

export function accountChoice(account: Account): Choice {
	const roles = [
		"買家",
		...account.roles.map((role) => staffTextOrUnknown(identityRole(role))),
	];
	const created = account.createTime
		? formatDateTimeShort(timestampDate(account.createTime))
		: "—";
	return {
		id: account.id,
		name: account.email || "沒有 Email",
		detail: `建立 ${created}・角色 ${roles.join("、")}`,
	};
}

function useIdentityClient() {
	return createClient(IdentityAdminService, useTransport());
}

type IdentityClient = ReturnType<typeof useIdentityClient>;

async function accountsByEmail(client: IdentityClient, email: string) {
	const accounts: Account[] = [];
	let pageToken = "";
	for (let page = 0; page < ACCOUNT_MAX_PAGES; page++) {
		const res = await client.listAccounts({
			email,
			pageSize: ACCOUNT_PAGE_SIZE,
			pageToken,
		});
		accounts.push(...res.accounts);
		if (!res.nextPageToken) return accounts;
		pageToken = res.nextPageToken;
	}
	throw new AdminError("account.tooManyPages", {
		email,
		pages: ACCOUNT_MAX_PAGES,
	});
}

async function accountById(client: IdentityClient, accountId: string) {
	try {
		const res = await client.getAccount({ accountId });
		return { account: res.account, missing: false };
	} catch (error) {
		const code = ConnectError.from(error).code;
		if (code === Code.NotFound) return { account: undefined, missing: true };
		if (code === Code.InvalidArgument)
			return { account: undefined, missing: false };
		throw error;
	}
}

async function accountByBuyerId(client: IdentityClient, buyerId: string) {
	try {
		const res = await client.listAccounts({ buyerId, pageSize: 1 });
		return res.accounts[0];
	} catch (error) {
		if (ConnectError.from(error).code === Code.InvalidArgument)
			return undefined;
		throw error;
	}
}

interface Hit {
	account: Account;
	match?: string;
}

interface Found {
	hits: Hit[];
	missingAccountId: boolean;
}

async function findById(client: IdentityClient, id: string): Promise<Found> {
	const [own, buyer] = await Promise.all([
		accountById(client, id),
		accountByBuyerId(client, id),
	]);
	const buyerMatch = buyer?.buyerId
		? "買家 ID 相符"
		: "買家 ID 相符（買家已關閉）";
	const hits: Hit[] = [];
	if (own.account)
		hits.push({
			account: own.account,
			match:
				buyer?.id === own.account.id
					? `帳號 ID、${buyerMatch}`
					: "帳號 ID 相符",
		});
	if (buyer && buyer.id !== own.account?.id)
		hits.push({ account: buyer, match: buyerMatch });
	return { hits, missingAccountId: own.missing };
}

function useAccountSearch(keyword: string | null) {
	const client = useIdentityClient();
	const query = useQuery({
		queryKey: ["search-select", "accounts", keyword],
		enabled: Boolean(keyword),
		queryFn: async (): Promise<Found> =>
			keyword?.includes("@")
				? {
						hits: (await accountsByEmail(client, keyword)).map((account) => ({
							account,
						})),
						missingAccountId: false,
					}
				: findById(client, keyword ?? ""),
	});
	return {
		hits: query.data?.hits ?? [],
		missingAccountId: query.data?.missingAccountId ?? false,
		loading: query.isLoading,
		error: query.error ? errorMessage(query.error) : "",
		retry: () => void query.refetch(),
		truncated: false,
	};
}

function accountHit({ account, match }: Hit): Choice {
	return { ...accountChoice(account), match };
}

function buyerHit({ account, match }: Hit): Choice {
	const choice = accountChoice(account);
	const detail = `帳號 ID ${account.id}・${choice.detail}`;
	return account.buyerId
		? { id: account.buyerId, name: choice.name, detail, match }
		: {
				id: account.id,
				name: choice.name,
				detail,
				match,
				unavailable: errorMessage(new AdminError("account.noBuyer")),
			};
}

function useAccountDetails(ids: readonly string[]) {
	const client = useIdentityClient();
	const queries = useQueries({
		queries: ids.map((id) => ({
			queryKey: ["search-select", "account", id],
			queryFn: () => accountById(client, id),
		})),
	});
	return new Map(
		queries.flatMap((query) => {
			const account = query.data?.account;
			return account ? [[account.id, accountChoice(account)] as const] : [];
		}),
	);
}

export const accountSource: SearchSource = {
	placeholder: "完整 Email、帳號 ID 或買家 ID",
	searchOnEmpty: false,
	useResults: function useAccountResults(keyword): SearchResults {
		const found = useAccountSearch(keyword);
		return { ...found, choices: found.hits.map(accountHit) };
	},
	useDetails: useAccountDetails,
};

export const authorityAccountSource: SearchSource = {
	...accountSource,
	useResults: function useAuthorityAccountResults(keyword): SearchResults {
		const found = useAccountSearch(keyword);
		const choices = found.hits.map(accountHit);
		if (
			keyword &&
			found.missingAccountId &&
			!choices.some((choice) => choice.id === keyword)
		)
			choices.push({
				id: keyword,
				name: `使用帳號 ID ${keyword}（查不到現存帳號，可能已刪除）`,
			});
		return { ...found, choices };
	},
};

const noDetails: ReadonlyMap<string, Choice> = new Map();

export const buyerSource: SearchSource = {
	...accountSource,
	useResults: function useBuyerResults(keyword): SearchResults {
		const found = useAccountSearch(keyword);
		return { ...found, choices: found.hits.map(buyerHit) };
	},
	useDetails: () => noDetails,
};
