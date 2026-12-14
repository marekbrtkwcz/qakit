import crypto from "node:crypto";
import type { Page } from "@playwright/test";

/**
 * Generates deterministic correlation headers (X-Request-ID + W3C traceparent)
 * derived from the test name and attempt number, so a failing E2E test can be
 * matched directly to backend logs and distributed traces and a red run can be
 * reproduced with the same IDs.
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
		"X-Request-ID": `e2e-${slug || "test"}-${digest.slice(48, 56)}`,
		traceparent: `00-${traceId}-${spanId}-01`,
	};
}

/**
 * Collects uncaught pageerror and console.error events for a page. In
 * afterEach/teardown, call the returned getter and assert the list is empty
 * (e.g. expect(errors()).toEqual([])) to fail on unexpected errors — the
 * getter itself only returns the collected errors.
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
