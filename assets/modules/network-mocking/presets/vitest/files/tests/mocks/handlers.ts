/**
 * Starter external API mock contract for Vitest (wire into MSW's `setupServer`
 * with `{ onUnhandledRequest: "error" }` once `msw` is installed).
 */
export interface MockEndpoint {
	method: "GET" | "POST" | "PUT" | "DELETE";
	url: string;
	status: number;
	body: Record<string, unknown>;
}

export const defaultExternalMocks: readonly MockEndpoint[] = [
	{
		method: "POST",
		url: "https://payments.example.test/v1/charges",
		status: 200,
		body: { id: "pay_test_001", status: "succeeded" },
	},
];
