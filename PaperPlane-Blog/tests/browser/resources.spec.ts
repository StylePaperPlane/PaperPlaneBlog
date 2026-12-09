import {expect, test} from '@playwright/test';
import type {Settings, Social, Talk, Friend} from '../../src/features/blog-api/types';

const social: Social = {socialGithub: '', socialEmail: '', socialBilibili: '', socialQQ: '', socialNeteaseCloud: ''};
const settings: Settings = {blogTitle: '契约站点', blogAuthor: '契约作者', blogDomain: '', userAccount: 'admin', userAvatar: '', ...social, openAiTokenConfigured: true, githubTokenConfigured: true, neteaseCookiesConfigured: true};
const talk: Talk = {talkKey: 7, talkTitle: '动态契约标题', content: '动态契约内容', createTime: '2026-10-18 12:00:00', updateTime: '2026-10-18 12:00:00'};
const friend: Friend = {friendKey: 8, siteName: '契约友链', siteUrl: 'https://example.test', avatar: '', description: '友链描述', status: 1};

test('public resources render and settings submit using the generated contract', async ({page}) => {
    let saved: unknown;
    await page.addInitScript(() => localStorage.setItem('core2AdminToken', 'isolated-browser-test-token'));
    await page.route('**/*', route => {
        const host = new URL(route.request().url()).hostname;
        return ['localhost', '127.0.0.1'].includes(host) ? route.continue() : route.abort();
    });
    await page.route('**/v2/**', route => route.fulfill({json: {tracks: [], playlists: []}}));
    await page.route('**/api/v2/**', route => {
        const request = route.request();
        const path = new URL(request.url()).pathname;
        let data: unknown = [];
        if (path === '/api/v2/profile') data = {userAvatar: '', blogAuthor: settings.blogAuthor, blogTitle: settings.blogTitle};
        if (path === '/api/v2/social') data = social;
        if (path === '/api/v2/talks') data = [talk];
        if (path === '/api/v2/friends') data = [friend];
        if (path === '/api/v2/admin/settings') {
            if (request.method() === 'PUT') {saved = request.postDataJSON(); data = null;}
            else data = settings;
        }
        const paged = Array.isArray(data) && (path.startsWith('/api/v2/notes') || path === '/api/v2/talks');
        return route.fulfill({json: {code: 200, message: 'ok', data, ...(paged ? {total: data.length, page: 1, pageSize: 100} : {})}});
    });
    await page.goto('/talk');
    await expect(page.getByText(talk.content, {exact: true})).toBeVisible({timeout: 30_000});
    await page.goto('/friends');
    await expect(page.getByText(friend.siteName, {exact: true})).toBeVisible();
    await page.goto('/dashboard/usercontrol');
    await expect(page.getByLabel('博客标题')).toHaveValue(settings.blogTitle);
    await page.getByLabel('博客标题').fill('契约更新标题');
    await page.getByRole('button', {name: '保存', exact: true}).click();
    const editable={blogTitle:settings.blogTitle,blogAuthor:settings.blogAuthor,blogDomain:settings.blogDomain,userAccount:settings.userAccount,userAvatar:settings.userAvatar,...social};
    await expect.poll(() => saved).toEqual({...editable, blogTitle: '契约更新标题', userPassword: ''});
});
