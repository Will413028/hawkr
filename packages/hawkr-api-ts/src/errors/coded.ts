export type ErrorValues = Readonly<Record<string, string | number>>;

export interface ErrorRef<C extends string> {
	code: C;
	values?: ErrorValues;
}

export class CodedError<C extends string = string>
	extends Error
	implements ErrorRef<C>
{
	override name = "CodedError";
	readonly code: C;
	readonly values?: ErrorValues;
	constructor(code: C, values?: ErrorValues, options?: ErrorOptions) {
		super(code, options);
		this.code = code;
		this.values = values;
	}
}
