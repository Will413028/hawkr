const NAMES = ["API_BASE_URL", "NEXT_PUBLIC_API_BASE_URL"] as const;

export function withoutApiBasePins(): () => void {
	const saved = NAMES.map((name) => [name, process.env[name]] as const);
	for (const name of NAMES) delete process.env[name];
	return () => {
		for (const [name, value] of saved) {
			if (value === undefined) delete process.env[name];
			else process.env[name] = value;
		}
	};
}

export function withApiBase(base: string): () => void {
	const saved = NAMES.map((name) => [name, process.env[name]] as const);
	for (const name of NAMES) process.env[name] = base;
	return () => {
		for (const [name, value] of saved) {
			if (value === undefined) delete process.env[name];
			else process.env[name] = value;
		}
	};
}
