import type { Page, Route } from "@playwright/test";

export interface PaymentMockOptions {
	status?: number;
	body?: Record<string, unknown>;
}

/**
 * Deterministically intercepts outbound third-party payment gateway calls
 * so E2E tests never depend on external sandbox uptime.
 */
export async function mockExternalPayment(
	page: Page,
	options: PaymentMockOptions = {},
): Promise<void> {
	const status = options.status ?? 200;
	const body = options.body ?? { id: "pay_test_001", status: "succeeded" };

	await page.route("https://payments.example.test/v1/charges**", async (route: Route) => {
		await route.fulfill({
			status,
			contentType: "application/json",
			body: JSON.stringify(body),
		});
	});
}
