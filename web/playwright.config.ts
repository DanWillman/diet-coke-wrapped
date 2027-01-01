import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: 'e2e',
  fullyParallel: false,
  workers: 1,
  timeout: 30_000,
  use: {
    baseURL: 'http://localhost:8092',
    ...devices['iPhone 13'],
    browserName: 'chromium',
    serviceWorkers: 'allow',
  },
  webServer: {
    command: 'npm run build && ./scripts/e2e-server.sh',
    url: 'http://localhost:8092/healthz',
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
