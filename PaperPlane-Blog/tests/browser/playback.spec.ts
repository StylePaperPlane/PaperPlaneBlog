import {test, expect} from '@playwright/test';
declare global {interface Window {playbackTest: {seek(seconds: number): Promise<void>; release(): void}}}
for (const format of ['mp3','flac']) {
    test(`${format}: play, pause, seek, resume and isolated virtual URL`, async ({page, context}) => {
        const virtualRequests: string[] = [];
        page.on('request', request => {if (new URL(request.url()).pathname.startsWith('/__media/')) virtualRequests.push(request.url());});
        await page.goto(`/tests/browser/player.html?format=${format}`);
        await page.waitForFunction(() => Boolean(window.playbackTest));
        const started = Date.now();
        await page.getByRole('button', {name: '播放', exact: true}).click();
        await expect(page.locator('#status')).toHaveText('playing', {timeout: 30_000});
        const startupMs = Date.now() - started;
        expect(startupMs).toBeLessThan(8_000);
        await expect.poll(() => page.locator('audio').evaluate(a => a.currentTime)).toBeGreaterThan(0.3);
        await page.locator('audio').evaluate(a => a.pause());
        const sought = Date.now();
        await page.evaluate(() => window.playbackTest.seek(75));
        await page.locator('audio').evaluate(a => a.play());
        await expect.poll(() => page.locator('audio').evaluate(a => a.currentTime)).toBeGreaterThan(75.3);
        await test.info().attach('timings.json', {body: JSON.stringify({startupMs, seekMs: Date.now() - sought}), contentType: 'application/json'});
        const url = virtualRequests[0];
        const other = await context.newPage();await other.goto('/tests/browser/player.html');
        const status = await other.evaluate(async url => (await fetch(url!)).status, url);
        expect(status).toBe(410);
        await page.evaluate(() => window.playbackTest.release());
    });
}
test('revocation stops buffered audio within thirty seconds', async ({page, request}) => {
    await page.goto('/tests/browser/player.html');await page.getByRole('button', {name: '播放', exact: true}).click();
    await expect(page.locator('#status')).toHaveText('playing', {timeout: 30_000});
    const response = await request.get('/v2/admin/risk', {headers: {Authorization: 'isolated-admin'}});
    const snapshot = await response.json();
    const id = snapshot.data.sessions[0].sessionId;
    const started = Date.now();
    expect((await request.post(`/v2/admin/risk/sessions/${id}/revoke`, {headers: {Authorization: 'isolated-admin'}})).ok()).toBeTruthy();
    await expect.poll(() => page.locator('audio').evaluate(a => a.paused && !a.getAttribute('src')), {timeout: 30_000}).toBeTruthy();
    expect(Date.now() - started).toBeLessThan(30_000);
});

test('network failure stops playback and a restored connection can start a new lease', async ({page, context}) => {
    await page.goto('/tests/browser/player.html');await page.getByRole('button', {name: '播放', exact: true}).click();
    await expect(page.locator('#status')).toHaveText('playing', {timeout: 15_000});
    await context.setOffline(true);
    await expect.poll(() => page.locator('audio').evaluate(a => a.paused && !a.getAttribute('src')), {timeout: 30_000}).toBeTruthy();
    await context.setOffline(false);
    await page.getByRole('button', {name: '播放', exact: true}).click();
    await expect(page.locator('#status')).toHaveText('playing', {timeout: 15_000});
    await expect.poll(() => page.locator('audio').evaluate(a => a.currentTime)).toBeGreaterThan(0.3);
    await page.evaluate(() => window.playbackTest.release());
});

test('background playback renews and a second tab takes over the device lease', async ({page, context}) => {
    await page.goto('/tests/browser/player.html');await page.getByRole('button', {name: '播放', exact: true}).click();
    await expect(page.locator('#status')).toHaveText('playing', {timeout: 15_000});
    const other = await context.newPage();await other.goto('/tests/browser/player.html?format=flac');
    await expect.poll(() => page.locator('audio').evaluate(a => a.currentTime), {timeout: 18_000}).toBeGreaterThan(11);
    await other.getByRole('button', {name: '播放', exact: true}).click();
    await expect(other.locator('#status')).toHaveText('playing', {timeout: 15_000});
    await expect.poll(() => page.locator('audio').evaluate(a => a.paused && !a.getAttribute('src')), {timeout: 30_000}).toBeTruthy();
    await other.evaluate(() => window.playbackTest.release());
});

for (const restriction of ['disabled', 'blocked'] as const) {
    test(`${restriction}: authoritative restriction stops buffered playback`, async ({page, request}) => {
        await page.goto('/tests/browser/player.html');
        await page.getByRole('button', {name: '播放', exact: true}).click();
        await expect(page.locator('#status')).toHaveText('playing', {timeout: 15_000});
        const headers={Authorization:'isolated-admin'};
        const catalog=await (await request.get('/v2/catalog')).json();
        const track=catalog.data.tracks.find((item:{audioFormat:string})=>item.audioFormat==='mp3');
        const snapshot=await (await request.get('/v2/admin/risk',{headers})).json();
        const device=snapshot.data.sessions[0].device;
        try {
            const started=Date.now();
            const result=restriction==='disabled'
                ? await request.patch(`/v2/admin/tracks/${track.musicKey}`,{headers,data:{enabled:false}})
                : await request.patch(`/v2/admin/risk/devices/${device}`,{headers,data:{blocked:true}});
            expect(result.ok()).toBeTruthy();
            await expect.poll(()=>page.locator('audio').evaluate(a=>a.paused && !a.getAttribute('src')),{timeout:30_000}).toBeTruthy();
            expect(Date.now()-started).toBeLessThan(30_000);
        } finally {
            if(restriction==='disabled') await request.patch(`/v2/admin/tracks/${track.musicKey}`,{headers,data:{enabled:true}});
            else await request.patch(`/v2/admin/risk/devices/${device}`,{headers,data:{blocked:false}});
        }
    });
}

test('a retryable authorization dependency error stops buffered playback', async ({page,request}) => {
    let leaseId:string|undefined;
    page.on('request',event=>{const match=/\/v2\/playback\/leases\/([a-f0-9-]{36})\/keys$/.exec(new URL(event.url()).pathname);if(match) leaseId=match[1];});
    await page.goto('/tests/browser/player.html');
    await page.getByRole('button', {name:'播放',exact:true}).click();
    await expect(page.locator('#status')).toHaveText('playing',{timeout:15_000});
    expect(leaseId).toBeTruthy();
    const control='http://127.0.0.1:4180/faults/renew';
    expect((await request.post(control,{data:{id:leaseId,enabled:true}})).ok()).toBeTruthy();
    try {await expect.poll(()=>page.locator('audio').evaluate(a=>a.paused && !a.getAttribute('src')),{timeout:30_000}).toBeTruthy();}
    finally {await request.post(control,{data:{id:leaseId,enabled:false}});}
});
