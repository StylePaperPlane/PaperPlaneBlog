import {defineConfig, devices} from '@playwright/test';
export default defineConfig({
    testDir: './tests/browser', timeout: 60_000, workers: 1, retries: 0,
    use: {baseURL: 'http://localhost:4173', trace: 'retain-on-failure'},
    projects: [
        {name: 'chromium', use: {...devices['Desktop Chrome']}},
        {name: 'firefox', use: {...devices['Desktop Firefox']}},
        {name: 'webkit', use: {...devices['Desktop Safari']}},
    ],
    webServer: {command: 'npm run dev -- --host 0.0.0.0 --port 4173 --strictPort', url: 'http://localhost:4173/tests/browser/player.html', reuseExistingServer: process.env.CHECK_MANAGED_SERVER === 'true' || !process.env.CI, env: {VITE_HTTP_BASEURL: '', VITE_MEDIA_BASE_URL: 'http://localhost:4173', VITE_LOGIN_TURNSTILE_SITE_KEY: '1x00000000000000000000AA'}},
});
