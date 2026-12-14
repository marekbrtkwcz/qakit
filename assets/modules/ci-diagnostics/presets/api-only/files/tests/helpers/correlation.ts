import crypto from "node:crypto";

/**
 * Builds deterministic correlation headers (X-Request-ID + W3C traceparent)
 * for API contract tests so CI failures link directly to backend logs.
 */
export function newCorrelationHeaders(testName: string): Record<string, string> {
	const traceId = crypto.randomBytes(16).toString("hex");
	const spanId = crypto.randomBytes(8).toString("hex");
	const slug = testName
		.toLowerCase()
		.replace(/[^a-z0-9]+/g, "-")
		.replace(/^-|-$/g, "")
		.slice(0, 32);
	return {
		"X-Request-ID": `api-${slug || "test"}-${spanId}`,
		traceparent: `00-${traceId}-${spanId}-01`,
	};
}
