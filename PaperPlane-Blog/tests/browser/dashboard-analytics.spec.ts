import {expect, test} from '@playwright/test';

test('overview shows live totals, both charts and separate article and music tables', async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('core2AdminToken', 'dashboard-test'));
    let calls = 0;
    await page.route('**/api/v2/**', route => {
        const path = new URL(route.request().url()).pathname;
        let data: unknown = [];
        if (path === '/api/v2/admin/analytics') data = {
            timezone: 'Asia/Shanghai', musicActive: true,
            site: {lifetime: 1234 + calls++, week: 39, today: 9},
            days: Array.from({length: 7}, (_, i) => ({date: `2026-12-0${i + 3}`, count: i + 2})),
            articles: [{id: 11, title: '文章甲', lifetime: 63, week: 8, today: 2}],
            music: [{id: 11, title: '音乐甲', lifetime: 16, week: 5, today: 1}],
        };
        if (path.endsWith('/profile')) data = {blogTitle: 'PaperPlane', blogAuthor: '管理员'};
        return route.fulfill({json: {code: 200, data, total: 0}});
    });
    await page.goto('/dashboard');
    await expect(page).toHaveURL(/\/dashboard\/analytics$/);
    await expect(page.getByRole('heading', {name: '访问概览'})).toBeVisible({timeout: 15000});
    await expect(page.locator('.analytics-totals dd')).toHaveText(['1,234', '39', '9']);
    await expect(page.getByRole('img', {name: '近七天每日访问次数'})).toBeVisible();
    await expect(page.locator('.analytics-ranking')).toContainText('文章甲');
    await expect(page.getByRole('row', {name: /文章甲/})).toContainText('63');
    await expect(page.getByRole('row', {name: /音乐甲/})).toContainText('16');
    await page.getByRole('button', {name: '刷新'}).click();
    await expect(page.locator('.analytics-totals dd').first()).toHaveText('1,235');

    await page.getByRole('button', {name: '图库', exact: true}).click();
    const album = page.locator('.dashboard-toolbar');
    await expect(album.getByRole('heading', {name: '图库'})).toBeVisible();
    await expect(album.getByRole('button', {name: /删除/})).toBeDisabled();
    await expect(album.getByRole('button', {name: /上传/})).toBeEnabled();
    const heights = await album.locator('button').evaluateAll(buttons => buttons.map(button => button.getBoundingClientRect().height));
    expect(new Set(heights).size).toBe(1);
    await page.getByRole('button', {name: '说说', exact: true}).click();
    await expect(page.locator('.dashboard-toolbar').getByRole('button', {name: /添加/})).toBeEnabled();
});
