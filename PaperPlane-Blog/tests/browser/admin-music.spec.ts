import {expect, test} from '@playwright/test';

const tracks = Array.from({length: 21}, (_, index) => ({
    musicKey: index + 1,
    assetId: `fixture-${index + 1}`,
    title: `测试曲目 ${index + 1}`,
    artist: '测试歌手',
    audioFormat: 'mp3',
    sortOrder: index + 1,
    enabled: true,
}));

for (const viewport of [{width: 1920, height: 950}, {width: 393, height: 760}]) {
    test(`music pagination stays visible at the end of the scroll area (${viewport.width}px)`, async ({page}) => {
        await page.setViewportSize(viewport);
        await page.addInitScript(() => localStorage.setItem('core2AdminToken', 'isolated-music-test'));
        await page.route('**/*', route => {
            const url = new URL(route.request().url());
            if (url.pathname === '/v2/admin/tracks') return route.fulfill({json: {data: tracks}});
            if (url.pathname === '/v2/admin/playlists') return route.fulfill({json: {data: []}});
            if (url.pathname.startsWith('/api/v2/')) return route.fulfill({json: {code: 200, data: []}});
            return ['localhost', '127.0.0.1'].includes(url.hostname) ? route.continue() : route.abort();
        });

        await page.goto('/dashboard/music');
        await expect(page.getByText(/共 21 首歌曲/)).toBeVisible();
        const content = page.locator('.music-admin-content');
        const pageThree = content.locator('.ant-pagination-item[title="3"]');

        // Scroll only the visible right panel, as the user does. Playwright's click
        // would otherwise scroll overflow:hidden ancestors to reveal clipped controls.
        await content.evaluate(element => {element.scrollTop = element.scrollHeight;});
        await expect(pageThree).toBeInViewport({ratio: 0.95});
        await pageThree.click();
        await expect(pageThree).toHaveClass(/ant-pagination-item-active/);
        await expect(content.getByText('测试曲目 21', {exact: true})).toBeVisible();
        await expect(content.locator('tbody').getByRole('button', {name: '编辑'})).toHaveCount(5);
        await content.getByRole('row').filter({hasText: '测试曲目 21'}).getByRole('button', {name: '编辑'}).click();
        await expect(page.getByRole('dialog')).toBeVisible();
    });
}
