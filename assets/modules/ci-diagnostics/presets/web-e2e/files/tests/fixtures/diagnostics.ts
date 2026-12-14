import crypto from "node:crypto";
import type { Page } from "@playwright/test";

/**
 * Generates correlation headers (X-Request-ID + W3C traceparent) so a failing
 * E2E test can be matched directly to backend logs and distributed traces.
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
		"X-Request-ID": `e2e-${slug || "test"}-${spanId}`,
		traceparent: `00-${traceId}-${spanId}-01`,
	};
}

/**
 * Collects uncaught pageerror and console.error events for a page; call the
 * returned assertClean() in afterEach/teardown to fail on unexpected errors.
 */
export function attachConsoleErrorGuard(page: Page): () => string[] {
	const errors: string[] = [];
	page.on("pageerror", (err) => {
		errors.push(`pageerror: ${err.message}`);
	});
	page.on("console", (msg) => {
		if (msg.type() === "error") {
			errors.push(`console.error: ${msg.text()}`);
		}
	});
	return () => [...errors];
}
