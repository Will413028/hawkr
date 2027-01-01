export const REFERENCE_BATCH_SIZE = 100;

interface Waiter<T> {
	resolve: (value: T | undefined) => void;
	reject: (error: unknown) => void;
}

export function createBatcher<T>(
	load: (keys: string[]) => Promise<ReadonlyMap<string, T>>,
) {
	let pending = new Map<string, Waiter<T>[]>();

	const run = async (batch: [string, Waiter<T>[]][]) => {
		try {
			const found = await load(batch.map(([key]) => key));
			for (const [key, waiters] of batch)
				for (const waiter of waiters) waiter.resolve(found.get(key));
		} catch (error) {
			for (const [, waiters] of batch)
				for (const waiter of waiters) waiter.reject(error);
		}
	};

	const flush = () => {
		const entries = [...pending];
		pending = new Map();
		for (let at = 0; at < entries.length; at += REFERENCE_BATCH_SIZE)
			void run(entries.slice(at, at + REFERENCE_BATCH_SIZE));
	};

	return (key: string) =>
		new Promise<T | undefined>((resolve, reject) => {
			if (pending.size === 0) setTimeout(flush, 0);
			const waiters = pending.get(key) ?? [];
			waiters.push({ resolve, reject });
			pending.set(key, waiters);
		});
}
