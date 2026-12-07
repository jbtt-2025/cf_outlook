import fs from 'fs';
import { defineConfig, devices } from '@playwright/test';

const linuxChromium = ['/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome']
  .find(p => fs.existsSync(p));

const browserUse = process.env.PLAYWRIGHT_EXECUTABLE_PATH
  ? { launchOptions: { executablePath: process.env.PLAYWRIGHT_EXECUTABLE_PATH, args: ['--no-sandbox'] } }
  : linuxChromium
    ? { launchOptions: { executablePath: linuxChromium, args: ['--no-sandbox'] } }
    : { channel: 'chrome' as const };

export default defineConfig({
  testDir: './e2e',
  timeout: 30 * 1000,
  expect: {
    timeout: 5000,
  },
  fullyParallel: false,
  workers: 1,
  reporter: 'list',
  use: {
    baseURL: process.env.BASE_URL || 'http://127.0.0.1:5199',
    viewport: { width: 1280, height: 720 },
    ...browserUse,
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        ...browserUse,
      },
    },
  ],
});
