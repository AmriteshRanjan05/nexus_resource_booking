import { defineConfig } from "@playwright/test";

const env =
  (globalThis as { process?: { env?: Record<string, string | undefined> } }).process?.env ?? {};

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: false,
  workers: 1,
  retries: env.CI ? 1 : 0,
  timeout: 45_000,
  reporter: env.CI ? [["github"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: "http://localhost:5174",
    trace: "on-first-retry",
    screenshot: "only-on-failure",
  },
  webServer: [
    {
      command: "go -C ../backend run ./cmd/api",
      url: "http://localhost:8080/api/v1/health",
      reuseExistingServer: !env.CI,
      timeout: 60_000,
      env: {
        APP_ENV: "development",
        PORT: "8080",
        CORS_ORIGIN: "http://localhost:5174",
        DB_DSN:
          env.DB_DSN ??
          "nexus:nexus_dev_password@tcp(127.0.0.1:3307)/nexus?parseTime=true&loc=UTC&multiStatements=true",
        SESSION_TTL_HOURS: "168",
        LOG_LEVEL: "warn",
        TRUST_PROXY: "false",
      },
    },
    {
      command: "npm run preview -- --port 5174 --strictPort",
      url: "http://localhost:5174",
      reuseExistingServer: !env.CI,
      timeout: 60_000,
      env: {
        VITE_API_BASE_URL: "http://localhost:8080/api/v1",
      },
    },
  ],
});
