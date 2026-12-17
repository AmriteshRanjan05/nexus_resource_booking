import type {
  AvailabilityWindow,
  BookingDetail,
  BookingItem,
  BookingStatus,
  DashboardSummary,
  ResourceAvailabilityResponse,
  ResourceItem,
  UserProfile,
} from "../types/api";
import { apiRequest } from "./http";

function toQuery(params: Record<string, string | number | boolean | undefined>): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== "") {
      qs.set(k, String(v));
    }
  }
  const str = qs.toString();
  return str ? `?${str}` : "";
}

export const authApi = {
  register: (payload: { name: string; email: string; password: string }) =>
    apiRequest<{ user: UserProfile }>("/auth/register", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  login: (payload: { email: string; password: string }) =>
    apiRequest<{ user: UserProfile }>("/auth/login", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  logout: () => apiRequest<{ loggedOut: boolean }>("/auth/logout", { method: "POST" }),
  me: () => apiRequest<{ user: UserProfile }>("/auth/me"),
};

export const resourcesApi = {
  list: (
    params: {
      search?: string;
      category?: string;
      activeOnly?: boolean;
      page?: number;
      limit?: number;
    } = {},
  ) => apiRequest<ResourceItem[]>(`/resources${toQuery(params)}`),
  get: (id: string) => apiRequest<ResourceItem>(`/resources/${id}`),
  create: (payload: {
    name: string;
    category: string;
    description?: string;
    location?: string;
    capacity?: number;
    timezone?: string;
    isActive?: boolean;
    availabilityWindows?: AvailabilityWindow[];
  }) =>
    apiRequest<ResourceItem>("/resources", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  update: (
    id: string,
    payload: {
      name?: string;
      category?: string;
      description?: string;
      location?: string;
      capacity?: number;
      timezone?: string;
      isActive?: boolean;
      availabilityWindows?: AvailabilityWindow[];
    },
  ) =>
    apiRequest<ResourceItem>(`/resources/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  availability: (id: string, from: string, to: string) =>
    apiRequest<ResourceAvailabilityResponse>(
      `/resources/${id}/availability${toQuery({ from, to })}`,
    ),
};

export const bookingsApi = {
  create: (
    payload: {
      resourceId: string;
      title: string;
      notes?: string;
      startAt: string;
      endAt: string;
    },
    idempotencyKey?: string,
  ) =>
    apiRequest<BookingItem>("/bookings", {
      method: "POST",
      headers: idempotencyKey ? { "Idempotency-Key": idempotencyKey } : undefined,
      body: JSON.stringify(payload),
    }),
  list: (
    params: {
      mine?: boolean;
      status?: BookingStatus;
      resourceId?: string;
      page?: number;
      limit?: number;
    } = {},
  ) => apiRequest<BookingItem[]>(`/bookings${toQuery(params)}`),
  get: (id: string) => apiRequest<BookingDetail>(`/bookings/${id}`),
  cancel: (id: string) =>
    apiRequest<BookingItem>(`/bookings/${id}/cancel`, {
      method: "POST",
    }),
  dashboard: () => apiRequest<DashboardSummary>("/dashboard/summary"),
};
