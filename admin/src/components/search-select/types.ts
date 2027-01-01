export interface Choice {
	id: string;
	name?: string;
	detail?: string;
	accountId?: string;
}

export interface SearchResults {
	choices: readonly Choice[];
	loading: boolean;
	error: string;
	retry: () => void;
	truncated: boolean;
}

export interface SearchSource {
	placeholder: string;
	searchOnEmpty: boolean;
	useResults: (keyword: string | null) => SearchResults;
	useDetails: (ids: readonly string[]) => ReadonlyMap<string, Choice>;
	usePick: () => (choice: Choice) => Promise<Choice>;
}
