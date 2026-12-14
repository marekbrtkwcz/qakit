import crypto from "node:crypto";

/**
 * Builds deterministic correlation headers (X-Request-ID + W3C traceparent)
 * derived from the test name and attempt number for API contract tests, so CI
 * failures link directly to backend logs and reruns reproduce the same IDs.
 */
export function newCorrelationHeaders(testName: string, attempt = 1): Record<string, string> {
	const digest = crypto.createHash("sha256").update(`${testName}#${attempt}`).digest("hex");
	const traceId = digest.slice(0, 32);
	const spanId = digest.slice(32, 48);
	const slug = testName
		.toLowerCase()
		.replace(/[^a-z0-9]+/g, "-")
		.replace(/^-|-$/g, "")
		.slice(0, 32);
	return {
		"X-Request-ID": `api-${slug || "test"}-${digest.slice(48, 56)}`,
		traceparent: `00-${traceId}-${spanId}-01`,
	};
}
