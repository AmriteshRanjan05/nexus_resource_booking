export interface HealthData {
  status: "ok" | "degraded";
  service: string;
  database: "up" | "down";
  timestamp: string;
}

export const API_BASE_URL =
  import.meta.env.VITE_API_BASE_URL?.toString() || "http://localhost:8080/api/v1";

export async function fetchHealth(): Promise<HealthData> {
  const response = await fetch(`${API_BASE_URL}/health`, {
    method: "GET",
    credentials: "include",
    headers: { Accept: "application/json" },
  });

  if (!response.ok) {
    throw new Error(`Health check failed with status ${response.status}`);
  }

  const payload = (await response.json()) as { data: HealthData };
  return payload.data;
}
