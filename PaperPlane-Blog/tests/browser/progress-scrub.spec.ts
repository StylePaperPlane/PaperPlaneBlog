import {expect, test} from '@playwright/test';

test('native range drag tracks the pointer and commits once on release', async ({page}) => {
    await page.goto('/tests/browser/progress-scrub.html');
    const slider = page.getByRole('slider', {name: '播放进度'});
    const commits = page.getByLabel('定位次数');
    await expect(slider).toHaveValue('25');
    const bounds = await slider.boundingBox();
    if (!bounds) throw new Error('Missing progress slider');
    const y = bounds.y + bounds.height / 2;
    await page.mouse.move(bounds.x + bounds.width * 0.25, y);
    await page.mouse.down();
    await page.mouse.move(bounds.x + bounds.width * 0.8, y, {steps: 20});
    expect(Number(await slider.inputValue())).toBeGreaterThan(70);
    await expect(commits).toHaveText('0');
    await page.mouse.up();
    await expect(commits).toHaveText('1');
    await slider.press('ArrowLeft');
    await expect(commits).toHaveText('2');
});
