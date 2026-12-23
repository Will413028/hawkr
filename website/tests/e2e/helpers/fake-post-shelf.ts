export interface ShelfPost {
	id: string;
	body: string;
	status:
		| "POST_STATUS_DRAFT"
		| "POST_STATUS_PUBLISHED"
		| "POST_STATUS_UNPUBLISHED";
	publishTime?: string;
	etag: string;
}

export interface ShelfCall {
	method: string;
	message: Record<string, unknown>;
}

export function createPostShelf(seed: ShelfPost[] = []) {
	const posts: ShelfPost[] = seed.map((post) => ({ ...post }));
	const calls: ShelfCall[] = [];
	const requests = new Map<string, ShelfPost>();
	let created = 0;

	const pending = (post: ShelfPost) =>
		post.status !== "POST_STATUS_PUBLISHED" && Boolean(post.publishTime);

	const wire = ({ publishTime, ...post }: ShelfPost) => ({
		...post,
		...(publishTime && post.status !== "POST_STATUS_PUBLISHED"
			? { pendingSchedule: { publishTime } }
			: { publishTime }),
		updateTime: "2026-01-02T03:04:00Z",
	});

	const byId = (id: unknown) => posts.find((post) => post.id === id);

	function create(message: Record<string, unknown>): ShelfPost {
		const requestId = String(message.requestId);
		const replay = requests.get(requestId);
		if (replay) return replay;
		created += 1;
		const post: ShelfPost = {
			id: `00000000-0000-4000-8000-${String(created).padStart(12, "0")}`,
			body: String(message.body ?? ""),
			status: message.publishNow
				? "POST_STATUS_PUBLISHED"
				: "POST_STATUS_DRAFT",
			publishTime: message.publishTime
				? String(message.publishTime)
				: undefined,
			etag: "1",
		};
		requests.set(requestId, post);
		posts.unshift(post);
		return post;
	}

	function answer(method: string, message: Record<string, unknown>): unknown {
		calls.push({ method, message });
		const target = byId(message.postId);
		switch (method) {
			case "ListMyPosts":
				return {
					posts: posts
						.filter((post) => !message.status || post.status === message.status)
						.filter(
							(post) =>
								message.hasPendingSchedule === undefined ||
								pending(post) === message.hasPendingSchedule,
						)
						.map(wire),
					nextPageToken: "",
				};
			case "GetStoreSocialSummary":
				return {
					postCounts: [...new Set(posts.map((post) => post.status))].map(
						(status) => {
							const rows = posts.filter((post) => post.status === status);
							return {
								status,
								count: String(rows.length),
								scheduledCount: String(rows.filter(pending).length),
							};
						},
					),
				};
			case "GetMyPost":
				return { post: target && wire(target) };
			case "CreatePost":
				return { post: wire(create(message)) };
			case "SchedulePost":
				if (target) target.publishTime = String(message.publishTime);
				return { post: target && wire(target) };
			case "CancelPostSchedule":
				if (target) target.publishTime = undefined;
				return { post: target && wire(target) };
			case "DeletePost":
				if (target && message.etag === target.etag)
					posts.splice(posts.indexOf(target), 1);
				return {};
			default:
				return {};
		}
	}

	return {
		answer,
		calls,
		posts,
		callsTo: (method: string) => calls.filter((call) => call.method === method),
	};
}
