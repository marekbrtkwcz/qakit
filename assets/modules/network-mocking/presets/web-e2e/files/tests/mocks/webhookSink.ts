import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";

export interface CapturedWebhook {
	method: string;
	path: string;
	headers: Record<string, string | string[] | undefined>;
	body: string;
}

export interface WebhookSink {
	readonly url: string;
	received(): readonly CapturedWebhook[];
	clear(): void;
	close(): Promise<void>;
}

/**
 * Starts an isolated in-memory HTTP sink on an ephemeral localhost port (0)
 * to verify outbound webhooks, email deliveries, or OAuth callbacks without
 * external services or port collisions.
 */
export async function startWebhookSink(): Promise<WebhookSink> {
	const events: CapturedWebhook[] = [];

	const server = createServer((req: IncomingMessage, res: ServerResponse) => {
		const chunks: Buffer[] = [];
		req.on("data", (chunk: Buffer) => chunks.push(chunk));
		req.on("end", () => {
			events.push({
				method: req.method ?? "GET",
				path: req.url ?? "/",
				headers: req.headers,
				body: Buffer.concat(chunks).toString("utf8"),
			});
			res.writeHead(200, { "Content-Type": "application/json" });
			res.end(JSON.stringify({ ok: true }));
		});
	});

	await new Promise<void>((resolve, reject) => {
		server.once("error", reject);
		server.listen(0, "127.0.0.1", () => resolve());
	});

	const { port } = server.address() as AddressInfo;
	return {
		url: `http://127.0.0.1:${port}`,
		received: () => events,
		clear: () => {
			events.length = 0;
		},
		close: () =>
			new Promise<void>((resolve, reject) => {
				server.close((err) => (err ? reject(err) : resolve()));
			}),
	};
}
