import {expect, test} from '@playwright/test';
import type {components} from '../../src/features/blog-api/schema';

type Note = components['schemas']['NoteSummary'];
const makeNote = (id: number): Note => ({noteKey: id, noteTitle: `分页文章${String(id).padStart(3, '0')}`, noteCategory: 1, noteCategoryName: '技术', noteTags: '', cover: '', description: '分页摘要', isTop: 0, status: 'public', createTime: '2026-10-18 12:00:00', publishTime: '2026-10-18 12:00:00', updateTime: '2026-10-18 12:00:00'});
test.beforeEach(async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('core2AdminToken', 'isolated-pagination-test'));
    await page.route('**/*', route => ['localhost', '127.0.0.1'].includes(new URL(route.request().url()).hostname) ? route.continue() : route.abort());
    await page.route('**/v2/**', route => route.fulfill({json: {tracks: [], playlists: []}}));
    const notes: Note[] = Array.from({length: 105}, (_, index) => makeNote(105 - index));
    notes.unshift({...makeNote(106), noteTitle: '生活分类文章', noteCategory: 2, noteCategoryName: '生活'});
    notes.push(...Array.from({length: 9}, (_, i) => ({...makeNote(200 + i), status: 'private' as const})));
    const talks = Array.from({length: 105}, (_, i) => ({talkKey: 105 - i, talkTitle: `分页说说${105 - i}`, content: `说说内容${105 - i}`, createTime: '2026-10-18 12:00:00', updateTime: '2026-10-18 12:00:00'}));
    await page.route('**/api/v2/**', route => {
        const request = route.request(), url = new URL(request.url()), path = url.pathname;
        const search: Partial<components['schemas']['SearchNotesRequest']> = request.method() === 'POST' && path.endsWith('/search') ? request.postDataJSON() : {};
        const pageNumber = Number(search.page ?? url.searchParams.get('page') ?? 1);
        const size = Number(search.pageSize ?? url.searchParams.get('pageSize') ?? 100);
        let data: unknown = [];
        let pagination: {total: number; page: number; pageSize: number} | undefined;
        if (path.includes('/notes') && !/\/notes\/\d+$/.test(path)) {
            if (request.method() === 'DELETE') {
                const ids: number[] = request.postDataJSON();expect(ids.every(Number.isSafeInteger)).toBe(true);for (const id of ids) {const i = notes.findIndex(n => n.noteKey === id);if (i >= 0) notes.splice(i, 1);}
                data = null;
            } else {
                const filtered = notes.filter(n => (path.includes('/admin/') || n.status === 'public') && (!search.status || n.status === search.status) && (!search.title || n.noteTitle.includes(search.title)) && (!search.categories || n.noteCategoryName === search.categories) && !path.endsWith('/top'));
                data = filtered.slice((pageNumber - 1) * size, pageNumber * size);pagination = {total: filtered.length, page: pageNumber, pageSize: size};
            }
        } else if (/\/notes\/\d+$/.test(path)) data = {...makeNote(Number(path.split('/').at(-1))), noteContent: '# 分页详情'};
        else if (path === '/api/v2/talks') {data = talks.slice((pageNumber - 1) * size, pageNumber * size);pagination = {total: talks.length, page: pageNumber, pageSize: size};}
        else if (path === '/api/v2/categories') data = [
            {categoryKey: 1, categoryTitle: '技术', pathName: 'tech', introduce: '', icon: '', color: '#27a6cc', noteCount: 105},
            {categoryKey: 2, categoryTitle: '生活', pathName: 'life', introduce: '', icon: '', color: '#80bfd4', noteCount: 1},
        ];
        else if (path === '/api/v2/profile') data = {userAvatar: '', blogAuthor: '分页作者', blogTitle: '分页站点'};
        else if (path === '/api/v2/social') data = {};
        return route.fulfill({json: {code: 200, message: 'ok', data, ...pagination}});
    });
});

test('five homepage refreshes load the articles without overflowing read concurrency', async ({page}) => {
    let active = 0, longestQueue = 0, countReads = 0;
    await page.route('**/api/v2/**', async route => {
        const url = new URL(route.request().url());
        if (url.pathname === '/api/v2/notes' && url.searchParams.get('pageSize') === '1') countReads++;
        longestQueue = Math.max(longestQueue, ++active);
        await new Promise(resolve => setTimeout(resolve, 120));
        active--;
        await route.fallback();
    });
    await page.goto('/');
    for (let visit = 0; visit <= 5; visit++) {
        if (visit > 0) await page.reload();
        await expect(page.locator('.ArticleCard')).toHaveCount(6);
        await expect(page.locator('.frontElasticUnderlay')).toContainText('106 篇文章');
        await expect(page.getByRole('dialog', {name: '阅读访问保护'})).toHaveCount(0);
    }
    expect(longestQueue).toBeLessThanOrEqual(6);
    expect(countReads).toBe(6);
});

test('glass More stays in place while the next page loads', async ({page}) => {
    let finishPage!: () => void;
    const pending = new Promise<void>(resolve => {finishPage = resolve;});
    await page.route('**/api/v2/notes/page?*', async route => {
        if (new URL(route.request().url()).searchParams.get('page') === '2') await pending;
        await route.fallback();
    });
    await page.goto('/');
    await expect(page.locator('.ArticleCard')).toHaveCount(6, {timeout: 15_000});
    const button = page.locator('.feedMore');
    await expect(button).toHaveAttribute('data-glass-host', '');
    await expect(button.locator('canvas')).toHaveCount(1, {timeout: 15_000});
    await button.click();
    try {
        await expect(button).toHaveAccessibleName('加载中…');
        await expect(button).toBeDisabled();
        await expect(button.locator('canvas')).toHaveCount(1);
    } finally {
        finishPage();
    }
    await expect(page.locator('.ArticleCard')).toHaveCount(12);
    await expect(button).toHaveAccessibleName('More');
});

test.describe('mobile glass controls', () => {
    test.use({viewport: {width: 390, height: 844}, hasTouch: true, reducedMotion: 'reduce'});

    test('article actions and the expanding quick actions share the glass surface', async ({page}) => {
        await page.goto('/');
        const article = page.getByRole('button', {name: '查看文章', exact: true}).first();
        await article.scrollIntoViewIfNeeded();
        await expect(article).toHaveAttribute('data-glass-material', 'clear');
        await expect(article.locator('canvas')).toHaveCount(1);
        await expect(article).toHaveCSS('border-radius', '7px');

        const more = page.getByRole('button', {name: 'More', exact: true});
        await more.scrollIntoViewIfNeeded();
        await expect(more).toHaveAttribute('data-glass-material', 'clear');
        await expect(more.locator('canvas')).toHaveCount(1);
        const quickActions = page.getByRole('navigation', {name: '快捷操作'});
        const trigger = quickActions.getByRole('button', {name: /快捷操作/});
        const theme = quickActions.getByRole('button', {name: '深色模式'});
        const top = quickActions.getByRole('button', {name: '返回顶部'});
        await expect(trigger).toHaveAttribute('aria-expanded', 'false');
        await expect(theme).toBeHidden();
        await trigger.tap();
        await expect(trigger).toHaveAttribute('aria-expanded', 'true');
        for (const button of [trigger, theme, top]) {
            await expect(button).toHaveAttribute('data-glass-material', 'clear');
            await expect(button.locator('canvas')).toHaveCount(1);
        }

        const triggerRect = (await trigger.boundingBox())!;
        const themeRect = (await theme.boundingBox())!;
        const topRect = (await top.boundingBox())!;
        expect(Math.abs(triggerRect.x - themeRect.x)).toBeLessThan(1);
        expect(Math.abs(themeRect.x - topRect.x)).toBeLessThan(1);
        expect(Math.abs((triggerRect.y - themeRect.y) - (themeRect.y - topRect.y))).toBeLessThan(1);
        expect(topRect.y + topRect.height).toBeLessThan(themeRect.y);

        await theme.tap();
        await expect(theme).toHaveAttribute('aria-pressed', 'true');
        await trigger.press('Escape');
        await expect(trigger).toHaveAttribute('aria-expanded', 'false');
        await expect(top).toBeHidden();
        await trigger.tap();
        await top.tap();
        await expect.poll(() => page.evaluate(() => window.scrollY)).toBeLessThan(500);
        await expect(quickActions).toBeHidden();
    });
});

test('desktop navigation shares a sliding indicator and uses the current theme color', async ({page}) => {
    await page.setViewportSize({width: 1440, height: 900});
    await page.goto('/');
    const nav = page.getByRole('navigation', {name: '主导航'});
    const list = nav.getByRole('list');
    const style = () => list.evaluate(element => {
        const indicator = getComputedStyle(element, '::after');
        return {x: parseFloat(getComputedStyle(element).getPropertyValue('--nav-indicator-x')), transition: indicator.transitionProperty, color: indicator.backgroundColor};
    });
    const start = await style();
    await nav.getByRole('link', {name: '归档'}).click();
    await expect(nav.getByRole('link', {name: '归档'})).toHaveAttribute('aria-current', 'page');
    expect((await style()).x).toBeGreaterThan(start.x);
    expect((await style()).transition).toContain('transform');
    await page.emulateMedia({reducedMotion: 'reduce'});
    await page.locator('.themeToggle').click();
    expect((await style()).transition).toBe('none');
    expect((await style()).color).not.toBe(start.color);
});

test('archive loads past 100, keeps true counts and resets on category change', async ({page}) => {
    await page.goto('/times');
    await expect(page.locator('.archiveTitleRow')).toHaveCount(20);
    await expect(page.locator('.archiveSummary')).toContainText('106');
    for (let n = 2; n <= 6; n++) {await page.getByRole('button', {name: 'More', exact: true}).click();await expect(page.locator('.archiveTitleRow')).toHaveCount(Math.min(n * 20, 106));}
    await expect(page.getByRole('button', {name: 'More', exact: true})).toHaveCount(0);
    await expect(page.locator('.archiveTitleRow').filter({hasText: '分页文章001'})).toHaveCount(1);
    await page.getByRole('button', {name: /^技术\s*105$/}).click();
    await expect(page.locator('.archiveTitleRow')).toHaveCount(20);
    await expect(page.locator('.archiveTitleBoard .archiveSectionTitle')).toContainText('105 篇');
    await page.getByRole('button', {name: /^生活\s*1$/}).click();
    await expect(page.locator('.archiveTitleRow')).toHaveCount(1);
    await expect(page.locator('.archiveTitleRow')).toContainText('生活分类文章');
});

test('home and category feeds reuse More and expose articles after the first 100', async ({page}) => {
    await page.goto('/');
    await expect(page.locator('.ArticleCard')).toHaveCount(6);
    for (let n = 2; n <= 18; n++) {await page.getByRole('button', {name: 'More', exact: true}).click();await expect(page.locator('.ArticleCard')).toHaveCount(Math.min(n * 6, 106));}
    await expect(page.getByRole('button', {name: 'More', exact: true})).toHaveCount(0);
    await page.goto('/categories/tech');
    await expect(page.getByText('共有105篇文章', {exact: true})).toBeVisible();
    await expect(page.locator('.ArticleList > .article')).toHaveCount(6);
    for (let n = 2; n <= 18; n++) {await page.getByRole('button', {name: 'More', exact: true}).click();await expect(page.locator('.ArticleList > .article')).toHaveCount(Math.min(n * 6, 105));}
    await expect(page.getByRole('button', {name: 'More', exact: true})).toHaveCount(0);
});

test('failed pages retry in place and talks can load beyond 100', async ({page}) => {
    let failed = false;
    await page.route('**/api/v2/notes?*', route => {
        if (new URL(route.request().url()).searchParams.get('page') === '2' && !failed) {failed = true;return route.abort();}
        return route.fallback();
    });
    await page.goto('/times');
    await expect(page.locator('.archiveTitleRow')).toHaveCount(20);
    await page.getByRole('button', {name: 'More', exact: true}).click();
    await page.getByRole('button', {name: '加载失败，点击重试', exact: true}).click();
    await expect(page.locator('.archiveTitleRow')).toHaveCount(40);
    await page.goto('/talk');
    await expect(page.locator('.talkItem')).toHaveCount(10);
    for (let n = 2; n <= 11; n++) {await page.getByRole('button', {name: 'More', exact: true}).click();await expect(page.locator('.talkItem')).toHaveCount(Math.min(n * 10, 105));}
    await expect(page.locator('.talkItem').last()).toContainText('分页说说1');
    await expect(page.getByRole('button', {name: 'More', exact: true})).toHaveCount(0);
});

test('admin pagination preserves status and search filters', async ({page}) => {
    await page.goto('/dashboard/notes');
    await expect(page.locator('.ant-table-tbody .ant-table-row')).toHaveCount(8);
    await page.locator('.ant-pagination-item[title="15"]').click();
    await expect(page.locator('.ant-table-tbody .ant-table-row')).toHaveCount(3);
    await page.getByRole('tab', {name: '私密文章'}).click();
    await expect(page.locator('.ant-table-tbody .ant-table-row')).toHaveCount(8);
    await page.locator('.ant-pagination-item[title="2"]').click();
    await expect(page.locator('.ant-table-tbody .ant-table-row')).toHaveCount(1);
    await page.locator('.ant-table-row').getByRole('button', {name: /^删除文章/}).click();
    await page.getByRole('button', {name: /^删\s*除$/}).click();
    await expect(page.locator('.ant-table-tbody .ant-table-row')).toHaveCount(8);
    await expect(page.locator('.ant-pagination-item-active')).toHaveAttribute('title', '1');
    await page.getByLabel('文章标题', {exact: true}).fill('200');
    await page.getByRole('button', {name: /^搜\s*索$/}).click();
    await expect(page.locator('.ant-table-tbody .ant-table-row')).toHaveCount(1);
    await expect(page.locator('.ant-table-tbody')).toContainText('分页文章200');
});

for (const feed of [
    {path: '/', selector: '.ArticleCard', size: 6},
    {path: '/categories/tech', selector: '.ArticleList > .article', size: 6},
    {path: '/times', selector: '.archiveTitleRow', size: 20},
    {path: '/talk', selector: '.talkItem', size: 10},
]) {
    test(`More preserves the reading position on ${feed.path}`, async ({page}) => {
        await page.goto(feed.path);
        await expect(page.locator(feed.selector)).toHaveCount(feed.size);
        for (const keyboard of [false, true]) {
            const more = page.getByRole('button', {name: 'More', exact: true});
            await more.evaluate(button => button.scrollIntoView({block: 'center', behavior: 'instant'}));
            await page.waitForTimeout(600);
            await more.evaluate(button => button.addEventListener('click', () => {
                document.documentElement.dataset.moreClickY = String(window.scrollY);
            }, {capture: true, once: true}));
            if (keyboard) {await more.focus();await more.press('Enter');}
            else await more.click();
            const before = await page.evaluate(() => Number(document.documentElement.dataset.moreClickY));
            await expect(page.locator(feed.selector)).toHaveCount(feed.size * (keyboard ? 3 : 2));
            await page.waitForTimeout(600);
            const after = await page.evaluate(() => window.scrollY);
            expect(Math.abs(after - before), `scroll moved from ${before} to ${after}`).toBeLessThan(5);
        }
    });
}

test('More preserves the viewport when the last page removes the button', async ({page}) => {
    const notes = Array.from({length: 8}, (_, i) => makeNote(8 - i));
    await page.route('**/api/v2/notes/page?*', route => {
        const url = new URL(route.request().url());
        const current = Number(url.searchParams.get('page') ?? 1);
        const size = Number(url.searchParams.get('pageSize') ?? 100);
        return route.fulfill({json: {code: 200, message: 'ok', data: notes.slice((current - 1) * size, current * size), total: notes.length, page: current, pageSize: size}});
    });
    await page.goto('/');
    await expect(page.locator('.ArticleCard')).toHaveCount(6);
    const more = page.getByRole('button', {name: 'More', exact: true});
    await more.evaluate(button => button.scrollIntoView({block: 'center', behavior: 'instant'}));
    await page.waitForTimeout(600);
    await more.evaluate(button => button.addEventListener('click', () => {
        document.documentElement.dataset.moreClickY = String(window.scrollY);
    }, {capture: true, once: true}));
    await more.click();
    const before = await page.evaluate(() => Number(document.documentElement.dataset.moreClickY));
    await expect(page.locator('.ArticleCard')).toHaveCount(8);
    await expect(more).toHaveCount(0);
    await page.waitForTimeout(600);
    expect(Math.abs(await page.evaluate(() => window.scrollY) - before)).toBeLessThan(5);
});
