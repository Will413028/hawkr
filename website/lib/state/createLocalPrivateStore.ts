"use client";

import { create, type StateCreator } from "zustand";
import {
	createJSONStorage,
	devtools,
	type PersistOptions,
	persist,
} from "zustand/middleware";
import {
	LOCAL_PRIVATE_KEYS,
	type LocalPrivateKeyName,
} from "@/lib/auth/local-private-keys";
import { registerLocalPrivateReset } from "@/lib/auth/local-private-resets";

export interface LocalPrivateStoreConfig<S, P> {
	keyName: LocalPrivateKeyName;

	devtoolsName: string;

	defaults: P;
	partialize: (state: S) => P;

	persistOptions?: Omit<
		PersistOptions<S, P>,
		"name" | "partialize" | "storage"
	>;
}

type LocalPrivateInitializer<S, P> = StateCreator<
	S,
	[["zustand/devtools", never], ["zustand/persist", P]],
	[]
>;

export function createLocalPrivateStore<S extends object, P extends Partial<S>>(
	initializer: LocalPrivateInitializer<S, P>,
	config: LocalPrivateStoreConfig<S, P>,
) {
	const spec = LOCAL_PRIVATE_KEYS[config.keyName];
	const area = spec.in[0];
	const store = create<S>()(
		devtools(
			persist(
				initializer as StateCreator<
					S,
					[["zustand/devtools", never], ["zustand/persist", unknown]],
					[]
				>,
				{
					name: spec.key,
					partialize: config.partialize,
					storage: createJSONStorage(() =>
						area === "session" ? sessionStorage : localStorage,
					),
					...config.persistOptions,
				},
			),
			{
				name: config.devtoolsName,
				enabled: process.env.NODE_ENV === "development",
			},
		),
	);
	registerLocalPrivateReset(spec.key, () => {
		store.setState(config.defaults, false);
	});
	return store;
}
