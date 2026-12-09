import {expect, test} from '@playwright/test';

test.beforeEach(async ({page}) => {
    await page.setViewportSize({width: 1280, height: 800});
    await page.route('**/*', route => {
        const url = new URL(route.request().url());
        if (url.pathname === '/v2/catalog') return route.fulfill({json: {tracks: [], playlists: []}});
        if (url.pathname.startsWith('/api/v2/')) {
            const data = url.pathname.endsWith('/profile') ? {blogTitle: 'PaperPlane', blogAuthor: 'PaperPlane', userAvatar: ''} : [];
            return route.fulfill({json: {data, total: 0, page: 1, pageSize: 6}});
        }
        return ['127.0.0.1', 'localhost'].includes(url.hostname) ? route.continue() : route.abort();
    });
    await page.goto('/');
});

test('a theme switch plays one wave and locks both controls until it ends', async ({page}) => {
    test.skip(test.info().project.name === 'firefox' || test.info().project.name === 'webkit', 'Exercise the Chromium WebGL lens');
    const root = page.locator('#root .frontRoot');
    const toggle = root.locator('.themeToggle');
    const band = page.locator('canvas[data-sweep-band]');
    await toggle.evaluate(button => {button.click(); button.click(); button.click();});
    await expect(toggle).toBeDisabled();
    await expect(band).toHaveCount(1);
    const lens = page.locator('[data-theme-refraction]');
    await expect(lens).toBeAttached();
    const lensBounds = (await lens.boundingBox())!;
    expect(lensBounds.x).toBeGreaterThan(570);
    expect(lensBounds.y + lensBounds.height).toBeGreaterThan(400);
    expect(lensBounds.width).toBeLessThan(680);
    const overlay = page.locator('[data-theme-sweep]');
    await expect(overlay).toBeAttached();
    expect(await overlay.evaluate(element => getComputedStyle(element).maskImage)).toContain('feGaussianBlur');
    await toggle.evaluate(button => button.click());
    await expect(band).toHaveCount(0, {timeout: 8000});
    await expect(lens).toHaveCount(0);
    await expect(toggle).toBeEnabled();
    await expect(root).toHaveClass(/frontDark/);
    await expect(overlay).toHaveCount(0);
    await expect(root.locator('.headContainer')).toBeVisible();

    await page.emulateMedia({reducedMotion: 'reduce'});
    await toggle.click();
    await expect(root).not.toHaveClass(/frontDark/);
    await expect(toggle).toBeEnabled();
    await expect(band).toHaveCount(0);
});

test('mobile quick actions keep their glass and theme icon until the wave passes', async ({page, browserName}) => {
    test.skip(browserName !== 'chromium', 'Verify rendered WebGL button surfaces');
    await page.setViewportSize({width: 390, height: 844});
    await page.addStyleTag({content: '.frontScrollSurface {min-height: 300vh !important}'});
    await page.locator('#root .frontRoot').waitFor();
    await expect.poll(() => page.evaluate(() => {
        window.scrollTo({top: 650, behavior: 'instant'});
        return window.scrollY;
    })).toBeGreaterThan(500);

    const live = page.locator('#root .bottomMenu');
    const theme = live.getByRole('button', {name: '深色模式'});
    await live.getByRole('button', {name: '展开快捷操作'}).click({timeout: 8000});
    await expect(live.locator('button[data-glass-ready]')).toHaveCount(3);
    await theme.evaluate(button => button.click());
    const preview = page.locator('[data-theme-sweep] .bottomMenu');
    await expect(preview.locator('button[data-glass-ready] > canvas')).toHaveCount(3);
    const oldCanvases = await preview.locator('canvas').evaluateAll(canvases => canvases.map(canvas => {
        const glass = canvas as HTMLCanvasElement;
        const data = glass.getContext('2d')!.getImageData(0, 0, glass.width, glass.height).data;
        return data.some((alpha, index) => index % 4 === 3 && alpha > 0);
    }));
    expect(oldCanvases).toEqual([true, true, true]);
    await expect(preview.locator('.phoneSwitchMoon')).toBeVisible();
    await expect(preview.locator('.phoneSwitchSun')).toBeHidden();
    await expect(live.locator('.phoneSwitchMoon')).toBeHidden();
    await expect(live.locator('.phoneSwitchSun')).toBeVisible();
    await expect(theme).toBeDisabled();

    await page.evaluate(() => window.scrollBy(0, 200));
    const positions = await preview.evaluate(element => [...element.querySelectorAll('button')].map((copy, i) => {
        const source = document.querySelectorAll('#root .bottomMenu button')[i];
        return Math.abs(source.getBoundingClientRect().top - copy.getBoundingClientRect().top);
    }));
    expect(positions.every(delta => delta <= 1)).toBe(true);
    await expect(preview).toHaveCount(0);
    await expect(theme).toBeEnabled();
    await expect(theme).toHaveAttribute('aria-pressed', 'true');
});

test('refraction preserves hidden content and a translucent surface', async ({page, browserName}) => {
    test.skip(browserName !== 'chromium', 'Inspect Chromium refraction pixels');
    await page.addStyleTag({content: `
        .theme-refraction-test {position: fixed; inset: 0; z-index: 10000; pointer-events: none; background: rgb(30, 50, 80)}
        .theme-refraction-test::before {content: ''; position: absolute; inset: 0; background: rgba(50, 150, 180, .5)}
        .theme-refraction-hidden {position: absolute; inset: 0; background: rgb(240, 15, 25); mask-image: linear-gradient(transparent, transparent)}
        [data-sweep-band] {visibility: hidden}
    `});
    const toggle = page.locator('#root .themeToggle');
    await toggle.evaluate(button => {
        const fixture = document.createElement('div');
        fixture.className = 'theme-refraction-test';
        const hidden = document.createElement('div');
        hidden.className = 'theme-refraction-hidden';
        fixture.append(hidden);
        button.closest('.frontRoot')?.append(fixture);
        button.click();
    });
    const lens = page.locator('[data-glass-gather], [data-theme-refraction]');
    await expect(lens).toBeAttached();
    const bounds = (await lens.boundingBox())!;
    await expect.poll(() => lens.evaluate(el => Number(getComputedStyle(el).opacity)), {intervals: [10, 20, 30]}).toBeGreaterThan(0.1);
    const images = [];
    for (let i = 0; i < 3; i++) images.push((await page.screenshot({scale: 'css'})).toString('base64'));
    const samples = await page.evaluate(async ({images, bounds}) => {
        const canvas = document.createElement('canvas');
        const context = canvas.getContext('2d')!;
        let red = 0;
        let wrongComposite = 0;
        for (const png of images) {
            const img = new Image();
            img.src = 'data:image/png;base64,' + png;
            await img.decode();
            canvas.width = img.width;
            canvas.height = img.height;
            context.drawImage(img, 0, 0);
            const {data} = context.getImageData(bounds.x, bounds.y, bounds.width, bounds.height);
            for (let i = 0; i < data.length; i += 4) {
                if (data[i] > 170 && data[i+1] < 70 && data[i+2] < 80) red++;
            }
            const pixel = context.getImageData(Math.round(bounds.x + bounds.width * .5), Math.round(bounds.y + bounds.height * .45), 1, 1).data;
            if ([40, 100, 130].some((value, i) => Math.abs(value - pixel[i]) > 6)) wrongComposite++;
        }
        return {red, wrongComposite};
    }, {images, bounds});
    expect(samples).toEqual({red: 0, wrongComposite: 0});
    await expect(lens).toHaveCount(0);
});

test('the native lens bends the painted backdrop', async ({page, browserName}) => {
    test.skip(browserName !== 'chromium', 'Verify actual SVG displacement in Chromium');
    await page.addStyleTag({content: `
        .lens-probe {position: fixed; inset: 0; z-index: 10000; pointer-events: none;
          background: repeating-linear-gradient(90deg,#244872 0 6px,#f8f2d5 6px 12px)}
        [data-sweep-band] {visibility: hidden}
    `});
    await page.locator('#root .frontRoot').evaluate(root => {
        const probe = document.createElement('div');
        probe.className = 'lens-probe';
        root.append(probe);
    });
    await page.evaluate(async () => {
        // Keep the real lens at full strength for a compositor pixel check.
        const modulePath = '/src/features/theme-transition/liquid-glass/themeRefraction.ts';
        const {createThemeRefraction} = await import(modulePath);
        const lens = createThemeRefraction({x: 900, y: 300}, 250);
        lens?.set(1);
    });
    const lens = page.locator('[data-theme-refraction]');
    await expect(lens).toBeAttached();
    await expect(lens).toHaveCSS('backdrop-filter', /paperplane-refraction/);
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    const bent = await page.screenshot({scale: 'css'});
    await page.addStyleTag({content: '[data-theme-refraction] {visibility: hidden}'});
    const flat = await page.screenshot({scale: 'css'});
    const changed = await page.evaluate(async frames => {
        const canvas = document.createElement('canvas');
        const ctx = canvas.getContext('2d')!;
        async function sample(png: string) {
            const image = new Image();
            image.src = 'data:image/png;base64,' + png;
            await image.decode();
            canvas.width = image.width;
            canvas.height = image.height;
            ctx.drawImage(image, 0, 0);
            return ctx.getImageData(780, 210, 240, 200).data;
        }
        const a = await sample(frames[0]), b = await sample(frames[1]);
        return a.filter((value, i) => i % 4 === 0 && Math.abs(value - b[i]) > 30).length;
    }, [bent.toString('base64'), flat.toString('base64')]);
    expect(changed).toBeGreaterThan(1000);
});

test('wheel input scrolls both themes together throughout the wave', async ({page, browserName}) => {
    await page.addStyleTag({content: '.frontRoot {min-height: 450vh}'});
    const live = page.locator('#root .frontRoot');
    const toggle = live.locator('.themeToggle');
    const overlay = page.locator('[data-theme-sweep]');
    await live.evaluate(element => {
        const marker = document.createElement('div');
        marker.className = 'theme-test-marker';
        marker.style.cssText = 'height:340vh;background:var(--front-body-color)';
        element.insertBefore(marker, element.children[1]);
    });
    await toggle.click();
    await expect(overlay).toBeAttached();
    await expect(live).toHaveClass(/frontDark/);
    await expect(overlay.locator('.theme-test-marker')).toHaveCSS('background-color', 'rgb(255, 247, 248)');
    await expect(live.locator('.theme-test-marker')).toHaveCSS('background-color', 'rgb(48, 61, 103)');

    await page.mouse.move(600, 430);
    // Firefox and WebKit dispatch wheel input less quickly through their test
    // drivers. One native scroll still exercises their layer synchronization.
    const steps = browserName === 'chromium' ? [1010, -410, 250] : [340];
    for (const delta of steps) {
        const previous = await page.evaluate(() => window.scrollY);
        await page.mouse.wheel(0, delta);
        await expect.poll(() => overlay.evaluate((element, [offset, direction]) => {
            return (window.scrollY - offset) * direction > 25 && Math.abs(window.scrollY - element.scrollTop) <= 1;
        }, [previous, Math.sign(delta)])).toBe(true);
        const geometry = await overlay.evaluate(async element => {
            await new Promise<void>(resolve => requestAnimationFrame(() => resolve()));
            const live = document.querySelector('#root .frontRoot')!;
            const top = (container: Element, selector: string) => container.querySelector(selector)!.getBoundingClientRect().top;
            return [top(element, '.theme-test-marker') - top(live, '.theme-test-marker'), top(element, '.frontHeader') - top(live, '.frontHeader'), top(element, '.HeroBackdrop') - top(live, '.HeroBackdrop')];
        });
        expect(geometry.every(delta => Math.abs(delta) <= 1)).toBe(true);
        await expect(toggle).toBeDisabled();
    }
    if (browserName === 'chromium') {
        // Hold the mask at mid-travel for a stable screenshot. The application
        // clock and wheel input still run at real speed.
        await page.addStyleTag({content: '[data-theme-sweep] {mask-position: 0px 52% !important} [data-sweep-band], [data-theme-refraction] {visibility: hidden}'});
        const screenshot = await page.screenshot({scale: 'css', timeout: 3000});
        const samples = await page.evaluate(async png => {
            const image = new Image();
            image.src = `data:image/png;base64,${png}`;
            await image.decode();
            const canvas = document.createElement('canvas');
            canvas.width = image.width;
            canvas.height = image.height;
            const context = canvas.getContext('2d')!;
            context.drawImage(image, 0, 0);
            return [120, 700].map(y => [...context.getImageData(590, y, 1, 1).data]);
        }, screenshot.toString('base64'));
        expect(samples).toEqual([[48, 61, 103, 255], [255, 247, 248, 255]]);
    }
    await expect(overlay).toHaveCount(0, {timeout: 3500});
    await expect(toggle).toBeEnabled();
    expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
});

test('an article directory keeps its fixed position and scrolls in both themes', async ({page}) => {
    await page.setViewportSize({width: 1600, height: 900});
    await page.route('**/api/v2/notes/1', route => route.fulfill({json: {code: 200, data: {
        noteKey: 1, noteTitle: 'Wave test', noteTags: '', cover: '',
        noteContent: Array.from({length: 28}, (_, i) => `## Section ${i + 1}\n\nParagraph`).join('\n\n'),
    }}}));
    await page.goto('/article/1');
    const list = page.getByRole('navigation', {name: '目录', exact: true}).getByRole('list');
    await expect(list.getByRole('link')).toHaveCount(28, {timeout: 15000});
    await page.locator('#root .themeToggle').click();
    const copy = page.locator('[data-theme-sweep] .readTocList');
    await expect(copy).toBeAttached();
    const box = (await list.boundingBox())!;
    await page.mouse.move(box.x + 25, box.y + 45);
    await page.mouse.wheel(0, 180);
    await expect.poll(() => copy.evaluate(element => {
        const live = document.querySelector('body > .readAside .readTocList')!;
        return live.scrollTop > 25 && Math.abs(element.scrollTop - live.scrollTop) <= 1 &&
            Math.abs(element.getBoundingClientRect().top - live.getBoundingClientRect().top) <= 1;
    })).toBe(true);
    await expect(page.getByRole('navigation', {name: '目录', exact: true})).toHaveCount(1);
    await expect(copy).toHaveCount(0);
});
