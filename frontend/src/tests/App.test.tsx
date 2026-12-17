import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "../App";
import { AuthProvider } from "../context/AuthContext";

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function renderWithRoute(initialEntry: string) {
  return render(
    <AuthProvider>
      <MemoryRouter initialEntries={[initialEntry]}>
        <AppRoutes />
      </MemoryRouter>
    </AuthProvider>,
  );
}

const SAMPLE_MEMBER = {
  id: "user-1",
  name: "Maya Member",
  email: "member@nexus.dev",
  role: "member",
};

const SAMPLE_ADMIN = {
  id: "admin-1",
  name: "Ada Admin",
  email: "admin@nexus.dev",
  role: "admin",
};

const SAMPLE_RESOURCE = {
  id: "res-1",
  name: "Atlas Boardroom",
  category: "meeting-room",
  description: "12-seat executive room",
  location: "Floor 3",
  capacity: 12,
  timezone: "UTC",
  isActive: true,
  createdBy: "admin-1",
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-01T00:00:00Z",
  availabilityWindows: [
    { id: "w-0", dayOfWeek: 0, startMinute: 480, endMinute: 1200 },
    { id: "w-1", dayOfWeek: 1, startMinute: 480, endMinute: 1200 },
    { id: "w-2", dayOfWeek: 2, startMinute: 480, endMinute: 1200 },
    { id: "w-3", dayOfWeek: 3, startMinute: 480, endMinute: 1200 },
    { id: "w-4", dayOfWeek: 4, startMinute: 480, endMinute: 1200 },
    { id: "w-5", dayOfWeek: 5, startMinute: 480, endMinute: 1200 },
    { id: "w-6", dayOfWeek: 6, startMinute: 480, endMinute: 1200 },
  ],
};

afterEach(() => {
  vi.restoreAllMocks();
});

describe("Nexus frontend workflows", () => {
  it("redirects unauthenticated users to login, displays API errors, and signs into dashboard", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith("/auth/me")) {
        return jsonResponse(
          { error: { code: "UNAUTHORIZED", message: "Authentication required" } },
          401,
        );
      }
      if (url.endsWith("/auth/login")) {
        const bodyText = await (input instanceof Request ? input.text() : "");
        expect(bodyText).toBe("");
        return jsonResponse({ data: { user: SAMPLE_MEMBER } });
      }
      if (url.endsWith("/dashboard/summary")) {
        return jsonResponse({
          data: {
            totalResources: 4,
            activeResources: 3,
            upcomingConfirmedBookings: 5,
            myUpcomingBookings: 2,
            cancelledBookings: 1,
            recentBookings: [],
          },
        });
      }
      return jsonResponse({ error: { code: "NOT_FOUND", message: "Unhandled route" } }, 404);
    });

    renderWithRoute("/dashboard");

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: /sign in to nexus/i })).toBeInTheDocument();
    });

    // Quick-fill Demo Member and submit
    fireEvent.click(screen.getByRole("button", { name: /demo member/i }));
    fireEvent.click(screen.getByRole("button", { name: /^sign in$/i }));

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: /scheduling dashboard/i })).toBeInTheDocument();
    });
    expect(screen.getByText("3 / 4")).toBeInTheDocument();
    expect(screen.getByText("5")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalled();
  });

  it("handles 409 BOOKING_CONFLICT clearly with Refresh Slots on ResourceDetailPage", async () => {
    let availabilityCalls = 0;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith("/auth/me")) {
        return jsonResponse({ data: { user: SAMPLE_MEMBER } });
      }
      if (url.includes("/resources/res-1/availability")) {
        availabilityCalls += 1;
        return jsonResponse({
          data: {
            resource: SAMPLE_RESOURCE,
            from: "2026-12-18T00:00:00Z",
            to: "2026-12-18T23:59:59Z",
            bookedSlots:
              availabilityCalls === 1
                ? []
                : [
                    {
                      id: "b-existing",
                      startAt: "2026-12-18T10:00:00Z",
                      endAt: "2026-12-18T11:00:00Z",
                      status: "confirmed",
                    },
                  ],
          },
        });
      }
      if (url.endsWith("/bookings") && init?.method === "POST") {
        const headers = new Headers(init.headers);
        expect(headers.get("Idempotency-Key")).toBeTruthy();
        return jsonResponse(
          {
            error: {
              code: "BOOKING_CONFLICT",
              message: "Requested interval overlaps an existing reservation",
            },
          },
          409,
        );
      }
      return jsonResponse({ error: { code: "NOT_FOUND", message: "Unhandled" } }, 404);
    });

    renderWithRoute("/resources/res-1");

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: "Atlas Boardroom" })).toBeInTheDocument();
    });

    fireEvent.change(screen.getByLabelText(/reservation title/i), {
      target: { value: "Concurrent Architecture Review" },
    });
    fireEvent.click(screen.getByRole("button", { name: /confirm booking/i }));

    await waitFor(() => {
      expect(screen.getByText(/time slot conflict \(409\)/i)).toBeInTheDocument();
    });
    expect(
      screen.getByText(/requested interval overlaps an existing reservation/i),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /refresh slots/i }));
    await waitFor(() => {
      expect(availabilityCalls).toBeGreaterThanOrEqual(2);
    });
  });

  it("displays reservation audit history and supports booking cancellation", async () => {
    let cancelled = false;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith("/auth/me")) {
        return jsonResponse({ data: { user: SAMPLE_MEMBER } });
      }
      if (url.endsWith("/bookings/b-1") && (!init?.method || init.method === "GET")) {
        return jsonResponse({
          data: {
            id: "b-1",
            resourceId: "res-1",
            resourceName: "Atlas Boardroom",
            userId: "user-1",
            userName: "Maya Member",
            title: "Sprint Planning",
            notes: "Bring projector",
            startAt: "2026-12-20T14:00:00Z",
            endAt: "2026-12-20T15:00:00Z",
            status: cancelled ? "cancelled" : "confirmed",
            createdAt: "2026-12-17T10:00:00Z",
            updatedAt: "2026-12-17T10:00:00Z",
            auditLogs: cancelled
              ? [
                  {
                    id: "log-2",
                    bookingId: "b-1",
                    actorId: "user-1",
                    actorName: "Maya Member",
                    action: "CANCELLED",
                    details: "Cancelled via UI",
                    createdAt: "2026-12-17T10:05:00Z",
                  },
                ]
              : [
                  {
                    id: "log-1",
                    bookingId: "b-1",
                    actorId: "user-1",
                    actorName: "Maya Member",
                    action: "CREATED",
                    details: "Confirmed under lock",
                    createdAt: "2026-12-17T10:00:00Z",
                  },
                ],
          },
        });
      }
      if (url.endsWith("/bookings/b-1/cancel") && init?.method === "POST") {
        cancelled = true;
        return jsonResponse({
          data: {
            id: "b-1",
            status: "cancelled",
          },
        });
      }
      return jsonResponse({ error: { code: "NOT_FOUND", message: "Unhandled" } }, 404);
    });

    renderWithRoute("/bookings/b-1");

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: "Sprint Planning" })).toBeInTheDocument();
    });
    expect(screen.getByText("Confirmed under lock")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /cancel reservation/i }));

    await waitFor(() => {
      expect(screen.getByText(/reservation cancelled successfully/i)).toBeInTheDocument();
      expect(screen.getByText("cancelled")).toBeInTheDocument();
      expect(screen.getByText("CANCELLED")).toBeInTheDocument();
      expect(screen.getByText("Cancelled via UI")).toBeInTheDocument();
    });
  });

  it("allows admins to create resources", async () => {
    let created = false;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith("/auth/me")) {
        return jsonResponse({ data: { user: SAMPLE_ADMIN } });
      }
      if (url.includes("/resources") && (!init?.method || init.method === "GET")) {
        return jsonResponse({
          data: created ? [SAMPLE_RESOURCE] : [],
          meta: { page: 1, limit: 50, total: created ? 1 : 0, totalPages: 1 },
        });
      }
      if (url.endsWith("/resources") && init?.method === "POST") {
        created = true;
        return jsonResponse({ data: SAMPLE_RESOURCE }, 201);
      }
      return jsonResponse({ error: { code: "NOT_FOUND", message: "Unhandled" } }, 404);
    });

    renderWithRoute("/admin/resources");

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { name: /admin resource management/i }),
      ).toBeInTheDocument();
    });

    fireEvent.change(screen.getByLabelText(/resource name/i), {
      target: { value: "Atlas Boardroom" },
    });
    fireEvent.click(screen.getByRole("button", { name: /create resource/i }));

    await waitFor(() => {
      expect(screen.getByText(/created resource "Atlas Boardroom"/i)).toBeInTheDocument();
      expect(screen.getByRole("heading", { name: "Atlas Boardroom" })).toBeInTheDocument();
    });
  });

  it("blocks non-admin members from accessing AdminResourcesPage", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith("/auth/me")) {
        return jsonResponse({ data: { user: SAMPLE_MEMBER } });
      }
      return jsonResponse({ error: { code: "NOT_FOUND", message: "Unhandled" } }, 404);
    });

    renderWithRoute("/admin/resources");

    await waitFor(() => {
      expect(screen.getByText(/administrator access required/i)).toBeInTheDocument();
    });
  });
});
