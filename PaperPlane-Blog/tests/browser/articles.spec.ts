import {expect, test} from '@playwright/test';
import type {components} from '../../src/features/blog-api/schema';

const note: components['schemas']['NoteSummary'] = {
    noteKey: 1, noteTitle: '契约测试文章', noteCategory: 1, noteCategoryName: '技术', noteTags: '',
    cover: '', description: '列表摘要标记', isTop: 0, status: 'public',
    createTime: '2026-10-18 12:00:00', updateTime: '2026-10-18 12:00:00', publishTime: '2026-10-18 12:00:00',
};
test('homepage and archive consume summaries; the article route fetches and renders its detail', async ({page}) => {
    let details = 0;
    await page.route('**/*', route => {
        const host = new URL(route.request().url()).hostname;
        return ['localhost', '127.0.0.1'].includes(host) ? route.continue() : route.abort();
    });
    await page.route('**/v2/**', route => route.fulfill({json: {tracks: [], playlists: []}}));
    await page.route('**/api/v2/**', route => {
        const path = new URL(route.request().url()).pathname;
        let data: unknown = [];
        if (path === '/api/v2/profile') data = {userAvatar: '', blogAuthor: '测试作者', blogTitle: '测试站点'};
        else if (path === '/api/v2/social') data = {};
        else if (path === '/api/v2/categories') data = [{categoryKey: 1, categoryTitle: '技术', pathName: 'tech', introduce: '', icon: '', color: '#123456', noteCount: 1}];
        else if (path === '/api/v2/notes/1') {details++; data = {...note, noteContent: '# 测试章节\n\n仅详情返回的正文标记'};}
        else if (path === '/api/v2/notes/top') data = [];
        else if (path.startsWith('/api/v2/notes')) data = [note];
        const paged = Array.isArray(data) && (path.startsWith('/api/v2/notes') || path === '/api/v2/talks');
        return route.fulfill({json: {code: 200, message: 'ok', data, ...(paged ? {total: data.length, page: 1, pageSize: 100} : {})}});
    });
    await page.goto('/');
    await expect(page.getByText('契约测试文章', {exact: true}).first()).toBeVisible({timeout: 30_000});
    expect(details).toBe(0);
    await page.goto('/times');
    await expect(page.getByText('契约测试文章', {exact: true}).first()).toBeVisible();
    expect(details).toBe(0);
    const openArticle = page.getByRole('button', {name: '查看文章', exact: true});
    await page.goto('/');
    await openArticle.scrollIntoViewIfNeeded();
    await expect(openArticle).toHaveAttribute('data-glass-host', '');
    await openArticle.press('Enter');
    await expect(page).toHaveURL(/\/article\/1$/);
    await expect(page.getByText('仅详情返回的正文标记', {exact: true})).toBeVisible();
    expect(details).toBe(1);
});

for (const firstLevel of [1, 3]) {
    test(`article contents show three compact levels starting at H${firstLevel}`, async ({page}) => {
        await page.setViewportSize({width: 1440, height: 900});
        const markdown = Array.from({length: 4}, (_, index) => `${'#'.repeat(firstLevel + index)} 目录测试 ${index + 1}\n\n${'正文段落。\n\n'.repeat(20)}`).join('\n');
        await page.route('**/v2/catalog', route => route.fulfill({json: {tracks: [], playlists: []}}));
        await page.route('**/api/v2/**', route => {
            const path = new URL(route.request().url()).pathname;
            const data = path === '/api/v2/notes/1' ? {...note, noteContent: markdown}
                : path === '/api/v2/profile' ? {userAvatar: '', blogAuthor: '测试作者', blogTitle: '测试站点'} : [];
            return route.fulfill({json: {code: 200, data, total: 0}});
        });
        await page.goto('/article/1');
        const contents = page.getByRole('navigation', {name: '目录', exact: true});
        const links = contents.getByRole('link');
        await expect(links).toHaveText(['目录测试 1', '目录测试 2', '目录测试 3']);
        const positions = await links.evaluateAll(items => items.map(item => item.getBoundingClientRect().x));
        expect(positions[1] - positions[0]).toBe(16);
        expect(positions[2] - positions[1]).toBe(16);
        expect((await links.first().boundingBox())!.height).toBeLessThan(32);
        await links.nth(1).click();
        await expect(page).toHaveURL(/#heading-1$/);
        await expect(links.nth(1)).toHaveAttribute('aria-current', 'location');
        await expect(page.locator(`#content h${firstLevel + 3}`)).toHaveText('目录测试 4');
    });
}

test('the article contents scroll without a visible scrollbar', async ({page}) => {
    await page.setViewportSize({width: 1440, height: 900});
    const markdown = Array.from({length: 20}, (_, index) => `## Section ${index + 1}\n\nParagraph.`).join('\n\n');
    await page.route('**/api/v2/**', route => {
        const path = new URL(route.request().url()).pathname;
        const data = path === '/api/v2/notes/1' ? {...note, noteContent: markdown} : [];
        return route.fulfill({json: {code: 200, data}});
    });
    await page.goto('/article/1');
    const list = page.getByRole('navigation', {name: '目录', exact: true}).getByRole('list');
    await expect(list.getByRole('link')).toHaveCount(20);
    await expect(list).toHaveCSS('scrollbar-width', 'none');
    await list.hover();
    await page.mouse.wheel(0, 190);
    await expect.poll(() => list.evaluate(element => element.scrollTop)).toBeGreaterThan(0);
});

test('article code uses the matching theme and the bundled JetBrains Mono NL font', async ({page}) => {
    await page.route('**/api/v2/**', route => {
        const path = new URL(route.request().url()).pathname;
        const data = path === '/api/v2/notes/1' ? {...note,
            noteContent: 'Inline `x !== y`\n\n```cpp\nconst std::wstring label = L"demo";\n```\n\n```\nplain code\n```',
        } : [];
        return route.fulfill({json: {code: 200, data}});
    });
    await page.goto('/article/1');
    const live = page.locator('#root');
    const code = live.locator('.articleCode');
    await expect(code).toHaveCSS('background-color', 'rgb(255, 245, 247)', {timeout: 15000});
    await expect(code.locator('.token.keyword')).toHaveCSS('color', 'rgb(145, 57, 149)');
    const samples = live.locator('[data-article-content] code');
    await expect(samples).toHaveCount(3);
    await expect(samples.first()).toHaveCSS('font-variant-ligatures', 'none');
    await expect(code.locator('code')).toHaveCSS('font-family', /JetBrains Mono NL/);
    expect(await page.evaluate(async () => (await document.fonts.load('400 14px "JetBrains Mono NL"')).length)).toBe(1);

    await live.locator('.themeToggle').click();
    const oldCode = page.locator('[data-theme-sweep] .articleCode');
    await expect(oldCode).toHaveCSS('background-color', 'rgb(255, 245, 247)');
    await expect(code).toHaveCSS('background-color', 'rgb(40, 44, 52)');
    await expect(code.locator('.token.keyword')).toHaveCSS('color', 'rgb(198, 120, 221)');
    await expect(code.locator('code')).toHaveCSS('color', 'rgb(217, 225, 238)');
    await expect(code.locator('code')).toHaveCSS('text-shadow', 'none');
    await expect(code.locator('.token.punctuation').first()).toHaveCSS('color', 'rgb(217, 225, 238)');
    await expect(live.locator('pre').last()).toHaveCSS('background-color', 'rgb(40, 44, 52)');
    await expect(oldCode).toHaveCount(0);
});
