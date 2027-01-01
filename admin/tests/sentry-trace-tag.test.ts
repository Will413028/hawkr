import assert from "node:assert/strict";
import { test } from "node:test";
import { Code, ConnectError } from "@connectrpc/connect";
import { tagBackendTrace } from "../src/lib/sentry/trace-tag";

const traced = () =>
	new ConnectError("boom", Code.Internal, { "X-Trace-Id": "abc123" });

test("tags backend_trace_id and the result code from a ConnectError", () => {
	const event = tagBackendTrace({} as { tags?: Record<string, unknown> }, {
		originalException: traced(),
	});
	assert.deepEqual(event.tags, {
		backend_trace_id: "abc123",
		connect_code: "Internal",
	});
});

test("preserves existing tags", () => {
	const event = tagBackendTrace(
		{ tags: { foo: "bar" } },
		{ originalException: traced() },
	);
	assert.equal(event.tags?.foo, "bar");
	assert.equal(event.tags?.backend_trace_id, "abc123");
});

test("no tag when error is not a ConnectError", () => {
	const event = tagBackendTrace({} as { tags?: Record<string, unknown> }, {
		originalException: new Error("plain"),
	});
	assert.equal(event.tags, undefined);
});

test("only the result code when the response carried no trace id", () => {
	const event = tagBackendTrace({} as { tags?: Record<string, unknown> }, {
		originalException: new ConnectError("down", Code.Unavailable),
	});
	assert.deepEqual(event.tags, { connect_code: "Unavailable" });
});

test("no tag when hint is absent", () => {
	const event = tagBackendTrace({} as { tags?: Record<string, unknown> });
	assert.equal(event.tags, undefined);
});
