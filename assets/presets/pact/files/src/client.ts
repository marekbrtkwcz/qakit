export interface HealthResponse {
  status: string;
  version: string;
}

export async function fetchHealth(baseUrl: string): Promise<HealthResponse> {
  const response = await fetch(`${baseUrl.replace(/\/$/, "")}/health`, {
    headers: { Accept: "application/json" },
  });
  if (!response.ok) {
    throw new Error(`GET /health failed with HTTP ${response.status}`);
  }
  return (await response.json()) as HealthResponse;
}
