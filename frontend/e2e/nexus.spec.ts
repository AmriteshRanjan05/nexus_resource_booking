import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

async function expectNoA11yViolations(page: Page, contextName: string) {
  const results = await new AxeBuilder({ page }).analyze();
  expect(
    results.violations,
    `${contextName} accessibility violations: ${JSON.stringify(results.violations, null, 2)}`,
  ).toEqual([]);
}

test.describe("Nexus E2E Scheduling, Concurrency UX, RBAC & Accessibility", () => {
  test("executes login, resource creation, slot lookup, booking, 409 conflict, cancel/audit, RBAC, and axe checks", async ({
    page,
    browser,
  }) => {
    const suffix = Date.now().toString().slice(-6);
    const resourceName = `E2E Robotics Lab ${suffix}`;
    const bookingTitle = `E2E Calibration Run ${suffix}`;

    // 1. Login + Axe on /login and /dashboard
    await page.goto("/login");
    await expect(page.getByRole("heading", { name: "Sign in to Nexus" })).toBeVisible();
    await expectNoA11yViolations(page, "Nexus /login");

    await page.getByRole("button", { name: "Demo Admin" }).click();
    await page.getByRole("button", { name: /^Sign in$/i }).click();

    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(page.getByRole("heading", { name: "Scheduling Dashboard" })).toBeVisible();
    await expectNoA11yViolations(page, "Nexus /dashboard");

    // 2. Admin resource creation + Axe on /admin/resources
    await page.getByRole("link", { name: "Admin Resources" }).click();
    await expect(page).toHaveURL(/\/admin\/resources$/);
    await expect(page.getByRole("heading", { name: "Admin Resource Management" })).toBeVisible();
    await expectNoA11yViolations(page, "Nexus /admin/resources");

    await page.getByLabel("Resource name").fill(resourceName);
    await page.getByLabel("Category").selectOption("laboratory");
    await page.getByLabel("Capacity").fill("4");
    await page.getByLabel("Location").fill("Engineering Annex E2E");
    await page.getByLabel("Description").fill("Real MySQL E2E booking verification resource");
    // Ensure Sun and Sat toggles are enabled too so any weekday works
    await page.getByRole("button", { name: "Sun", exact: true }).click();
    await page.getByRole("button", { name: "Sat", exact: true }).click();

    await page.getByRole("button", { name: "Create Resource" }).click();
    await expect(page.getByText(`Created resource "${resourceName}".`)).toBeVisible();
    await expect(page.getByRole("heading", { name: resourceName })).toBeVisible();

    // 3. Resource availability lookup + Axe on /resources and /resources/:id
    await page.getByRole("link", { name: "Resources", exact: true }).click();
    await expect(page).toHaveURL(/\/resources$/);
    await expectNoA11yViolations(page, "Nexus /resources");

    await page.getByLabel("Search").fill(resourceName);
    await page.getByRole("button", { name: "Apply Filters" }).click();
    await expect(page.getByRole("heading", { name: resourceName })).toBeVisible();
    await page.getByRole("link", { name: "View Availability & Book" }).click();

    await expect(page).toHaveURL(/\/resources\//);
    await expect(page.getByRole("heading", { name: resourceName })).toBeVisible();

    await page.getByLabel("Select UTC date").fill("2026-12-22");
    await expect(page.getByText("UTC Hourly Slots for 2026-12-22")).toBeVisible();
    await expectNoA11yViolations(page, "Nexus /resources/:id");

    // 4. Booking creation (14:00 - 15:00 UTC)
    await page.getByRole("button", { name: /14:00 - 15:00/i }).click();
    await page.getByLabel("Reservation title").fill(bookingTitle);
    await page.getByRole("button", { name: "Confirm Booking" }).click();

    await expect(page.getByText("Reservation Confirmed")).toBeVisible();
    await expect(page.getByRole("button", { name: /14:00 - 15:00.*Booked/i })).toBeDisabled();

    // 5. Overlapping booking rejection (409 Conflict) + Refresh Slots recovery
    await page.getByLabel("Reservation title").fill(`Conflict ${bookingTitle}`);
    await page.getByLabel("Start (UTC)").fill("14:00");
    await page.getByLabel("End (UTC)").fill("15:00");
    await page.getByRole("button", { name: "Confirm Booking" }).click();

    await expect(page.getByText("Time Slot Conflict (409)")).toBeVisible();
    await expectNoA11yViolations(page, "Nexus /resources/:id (409 conflict alert)");
    await page.getByRole("button", { name: "Refresh Slots" }).click();

    // 6. Booking details + My Reservations (/bookings & /bookings/:id)
    await page.getByRole("link", { name: "My Reservations" }).click();
    await expect(page).toHaveURL(/\/bookings$/);
    await expect(page.getByRole("link", { name: bookingTitle })).toBeVisible();
    await expectNoA11yViolations(page, "Nexus /bookings");

    await page.getByRole("link", { name: bookingTitle }).click();
    await expect(page).toHaveURL(/\/bookings\//);
    await expect(page.getByRole("heading", { name: bookingTitle })).toBeVisible();
    await expect(page.getByText("2026-12-22 14:00 UTC")).toBeVisible();
    await expectNoA11yViolations(page, "Nexus /bookings/:id");

    // 7. Booking cancellation & audit history persistence
    await page.getByRole("button", { name: "Cancel Reservation" }).click();
    await expect(page.getByText(/Reservation cancelled successfully/i)).toBeVisible();
    await expect(page.getByText("CANCELLED", { exact: true })).toBeVisible();

    await page.reload();
    await expect(page.getByText("CANCELLED", { exact: true })).toBeVisible();

    // 8 & 9. Unauthorized resource operations + Authentication rate-limit enforcement
    const memberContext = await browser.newContext();
    const memberPage = await memberContext.newPage();
    const memberEmail = `e2e-member-${suffix}@nexus.test`;

    await memberPage.goto("/register");
    await expectNoA11yViolations(memberPage, "Nexus /register");

    await memberPage.getByLabel("Full name").fill(`Member ${suffix}`);
    await memberPage.getByLabel("Email address").fill(memberEmail);
    await memberPage.getByLabel("Password").fill("StrongPass123!");
    await memberPage.getByRole("button", { name: "Create account" }).click();
    await expect(memberPage).toHaveURL(/\/dashboard$/);

    // Non-admin member blocked from /admin/resources UI & API
    await memberPage.goto("/admin/resources");
    await expect(memberPage.getByText("Administrator Access Required")).toBeVisible();
    const forbiddenRes = await memberPage.request.post("http://localhost:8080/api/v1/resources", {
      data: { name: "Unauthorized Lab", category: "laboratory" },
    });
    expect(forbiddenRes.status()).toBe(403);

    // Per-account authentication rate limit triggers 429 RATE_LIMITED cleanly after LoginAccountMax (10)
    const rateLimitEmail = `ratelimit-${suffix}@nexus.test`;
    for (let i = 0; i < 10; i++) {
      const attempt = await memberPage.request.post("http://localhost:8080/api/v1/auth/login", {
        data: { email: rateLimitEmail, password: "WrongPassword!" },
      });
      expect(attempt.status()).toBe(401);
    }
    const blocked = await memberPage.request.post("http://localhost:8080/api/v1/auth/login", {
      data: { email: rateLimitEmail, password: "WrongPassword!" },
    });
    expect(blocked.status()).toBe(429);
    const blockedJson = (await blocked.json()) as { error: { code: string } };
    expect(blockedJson.error.code).toBe("RATE_LIMITED");

    await memberContext.close();
  });
});
