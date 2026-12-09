import {expect, test} from '@playwright/test';

test('abnormal public reads share one bound challenge and resume without logging out', async ({page}) => {
    let verified = false, challenges = 0, verifications = 0, reads = 0;
    await page.addInitScript(() => {
        localStorage.setItem('core2AdminToken', 'fixture-login');
        window.turnstile = {
            render: (container, options) => {
                const button = document.createElement('button');
                button.textContent = '完成阅读验证';
                button.dataset.action = options.action;
                button.dataset.binding = options.cData || '';
                button.onclick = () => options.callback('fixture-single-use-token');
                container.append(button);
                return 'fixture-widget';
            },
            remove: () => {},
        };
    });
    await page.route('**/api/v2/**', async route => {
        const path = new URL(route.request().url()).pathname;
        if (path.endsWith('/challenge')) {challenges++; return route.fulfill({json: {data: {challengeId: 'bound-server-challenge', expiresAt: Date.now() / 1000 + 300}}});}
        if (path.endsWith('/verify')) {
            const body = route.request().postDataJSON();
            expect(body).toEqual({challengeId: 'bound-server-challenge', token: 'fixture-single-use-token'});
            verifications++; verified = true;
            return route.fulfill({json: {data: {verified: true}}});
        }
        reads++;
        return route.fulfill({status: verified ? 200 : 403, json: verified ? {data: []} : {reason: 'bulk_reading_detected', verificationRequired: true, retryAfter: 0}});
    });
    await page.goto('/tests/browser/site-access.html');
    await page.getByRole('button', {name: '读取文章', exact: true}).click();
    const challenge = page.getByRole('button', {name: '完成阅读验证'});
    await expect(challenge).toHaveAttribute('data-action', 'site_access');
    await expect(challenge).toHaveAttribute('data-binding', 'bound-server-challenge');
    await expect(page.getByTestId('read-status')).toHaveText('读取中');
    await challenge.click();
    await expect(page.getByTestId('read-status')).toHaveText('读取完成');
    expect({challenges, verifications, reads}).toEqual({challenges: 1, verifications: 1, reads: 4});
    expect(await page.evaluate(() => localStorage.getItem('core2AdminToken'))).toBe('fixture-login');
});

test('cooldown displays retry time and does not automatically repeat refused requests', async ({page}) => {
    let reads = 0;
    await page.route('**/api/v2/**', route => {
        reads++;
        return route.fulfill({status: 429, headers: {'Retry-After': '2'}, json: {reason: 'reader_rate_limited', retryAfter: 2, verificationRequired: false}});
    });
    await page.goto('/tests/browser/site-access.html');
    await page.getByRole('button', {name: '读取文章', exact: true}).click();
    await expect(page.getByRole('dialog')).toBeVisible();
    await expect(page.getByRole('button', {name: '重新读取'})).toBeDisabled();
    await expect(page.getByTestId('read-status')).toHaveText('读取受限');
    await expect(page.getByRole('button', {name: '重新读取'})).toBeEnabled({timeout: 5000});
    expect(reads).toBe(2);
});

test('a short concurrency conflict retries the affected read without blocking the page', async ({page}) => {
    let articleReads = 0, categoryReads = 0;
    await page.route('**/api/v2/**', route => {
        if (new URL(route.request().url()).pathname.endsWith('/categories')) categoryReads++;
        else if (++articleReads === 1) {
            return route.fulfill({status: 429, headers: {'Retry-After': '1'}, json: {reason: 'reader_concurrency_limited', retryAfter: 1}});
        }
        return route.fulfill({json: {data: []}});
    });
    await page.goto('/tests/browser/site-access.html');
    await page.getByRole('button', {name: '读取文章', exact: true}).click();
    await expect(page.getByTestId('read-status')).toHaveText('读取完成');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    expect({articleReads, categoryReads}).toEqual({articleReads: 2, categoryReads: 1});
});
