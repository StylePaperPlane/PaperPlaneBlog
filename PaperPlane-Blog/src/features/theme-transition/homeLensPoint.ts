type Point = {x: number; y: number};

export function homeLensPoint(control: HTMLElement): Point | undefined {
    const backdrop = document.querySelector('.HomeRevealShell .HeroBackdrop');
    if (!backdrop || control.getBoundingClientRect().top > innerHeight / 4) return;

    const rect = backdrop.getBoundingClientRect();
    if (rect.width <= 0 || rect.bottom <= 0) return;

    // Both cover images place the face at the same spot. Match background-size
    // and background-position so the lens follows the responsive crop.
    const aspectRatio = 5 / 3;
    const width = Math.max(rect.width, rect.height * aspectRatio);
    const height = width / aspectRatio;
    const horizontalPosition = parseFloat(getComputedStyle(backdrop).backgroundPositionX) / 100;
    const x = rect.left + (rect.width - width) * horizontalPosition + width * 0.71;
    const y = rect.top + (rect.height - height) / 2 + height * 0.30;
    if (x > 0 && x < innerWidth && y > 0 && y < innerHeight) return {x, y};
}
