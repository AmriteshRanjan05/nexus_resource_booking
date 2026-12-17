import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "../App";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("Nexus base application shell", () => {
  it("renders shell and displays healthy Go API and MySQL status", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(
        JSON.stringify({
          data: {
            status: "ok",
            service: "nexus-api",
            database: "up",
            timestamp: "2026-12-17T14:40:00Z",
          },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );

    render(<App />);

    expect(screen.getByText("Nexus")).toBeInTheDocument();
    expect(screen.getByText("Nexus Platform Initialization")).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText(/nexus-api \(ok\)/i)).toBeInTheDocument();
    });
    expect(screen.getByText(/Status: up/i)).toBeInTheDocument();
  });

  it("renders a clear alert when the Go API health check fails", async () => {
    vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("Connection refused"));

    render(<App />);

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    expect(screen.getByText("Connection refused")).toBeInTheDocument();
  });
});
