import type { ApiErrorBody, ApiSuccess, PaginationMeta } from "../types/api";

export const API_BASE_URL =
  import.meta.env.VITE_API_BASE_URL?.toString() || "http://localhost:8080/api/v1";

export class ApiClientError extends Error {
  public readonly status: number;
  public readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiClientError";
    this.status = status;
    this.code = code;
  }
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit = {},
): Promise<{ data: T; meta?: PaginationMeta; status: number }> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...options,
    credentials: "include",
    headers: {
      Accept: "application/json",
      ...(options.body ? { "Content-Type": "application/json" } : {}),
      ...options.headers,
    },
  });

  const text = await response.text();
  const parsed = text ? (JSON.parse(text) as ApiSuccess<T> | ApiErrorBody) : null;

  if (!response.ok) {
    const errBody = parsed as ApiErrorBody | null;
    throw new ApiClientError(
      response.status,
      errBody?.error?.code ?? "REQUEST_FAILED",
      errBody?.error?.message ?? `Request failed with status ${response.status}`,
    );
  }

  const successBody = parsed as ApiSuccess<T>;
  return {
    data: successBody.data,
    meta: successBody.meta,
    status: response.status,
  };
}
