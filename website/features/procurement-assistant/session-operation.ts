export interface SessionOperationIdentity {
	readonly generation: number;
	readonly clientRequestId: string;
	readonly requestId: string | null;
}

export interface SessionOperation extends SessionOperationIdentity {
	readonly signal: AbortSignal;
}

export interface SessionOperationGuard {
	begin(input: {
		clientRequestId: string;
		requestId: string | null;
	}): SessionOperation;
	invalidate(): void;
	isCurrent(operation: SessionOperationIdentity): boolean;
	acceptsResult(
		operation: SessionOperationIdentity,
		resultRequestId: unknown,
	): boolean;
}

export interface SessionMutationIdentity {
	readonly generation: number;
	readonly requestId: string | null;
}

export interface SessionGenerationGuard {
	capture(requestId: string | null): SessionMutationIdentity;
	invalidate(): void;
	isCurrent(
		identity: SessionMutationIdentity,
		currentRequestId: string | null,
	): boolean;
}

export interface ExclusiveMutationIdentity {
	readonly key: string;
	readonly generation: number;
}

export interface ExclusiveMutationGuard {
	begin(key: string): ExclusiveMutationIdentity | null;
	invalidate(): void;
	isCurrent(identity: ExclusiveMutationIdentity): boolean;
	finish(identity: ExclusiveMutationIdentity): void;
}

export function createExclusiveMutationGuard(): ExclusiveMutationGuard {
	let generation = 0;
	const active = new Map<string, ExclusiveMutationIdentity>();

	return {
		begin(key) {
			if (active.has(key)) return null;
			const identity = Object.freeze({ key, generation });
			active.set(key, identity);
			return identity;
		},
		invalidate() {
			generation += 1;
			active.clear();
		},
		isCurrent(identity) {
			return (
				identity.generation === generation &&
				active.get(identity.key) === identity
			);
		},
		finish(identity) {
			if (active.get(identity.key) === identity) active.delete(identity.key);
		},
	};
}

export function createSessionGenerationGuard(): SessionGenerationGuard {
	let generation = 0;
	return {
		capture(requestId) {
			return Object.freeze({ generation, requestId });
		},
		invalidate() {
			generation += 1;
		},
		isCurrent(identity, currentRequestId) {
			return (
				identity.generation === generation &&
				identity.requestId === currentRequestId
			);
		},
	};
}

export function createSessionOperationGuard(): SessionOperationGuard {
	let generation = 0;
	let current: {
		operation: SessionOperation;
		controller: AbortController;
	} | null = null;

	const invalidate = () => {
		generation += 1;
		const previous = current;
		current = null;
		previous?.controller.abort();
	};
	const isCurrent = (operation: SessionOperationIdentity) =>
		Boolean(
			current &&
				current.operation === operation &&
				!current.operation.signal.aborted &&
				current.operation.generation === operation.generation &&
				current.operation.clientRequestId === operation.clientRequestId &&
				current.operation.requestId === operation.requestId,
		);

	return {
		begin({ clientRequestId, requestId }) {
			const previous = current;
			generation += 1;
			const controller = new AbortController();
			const operation = Object.freeze({
				generation,
				clientRequestId,
				requestId,
				signal: controller.signal,
			});
			current = { operation, controller };
			previous?.controller.abort();
			return operation;
		},
		invalidate,
		isCurrent,
		acceptsResult(operation, resultRequestId) {
			return (
				isCurrent(operation) &&
				typeof resultRequestId === "string" &&
				resultRequestId.length > 0 &&
				(operation.requestId === null ||
					operation.requestId === resultRequestId)
			);
		},
	};
}
