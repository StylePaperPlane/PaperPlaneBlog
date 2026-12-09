export function sweepProgress(peek: number, fraction: number) {
    return peek + (1 - peek) * (1 - Math.max(0, 1 - fraction) ** 2.4);
}

export function themeMask(width: number, height: number, center: number, lag: number, feather: number) {
    const edge = Array.from({length: 17}, (_, i) => {
        const x = -0.02 + (1.04 * i) / 16;
        const across = Math.max(-1, Math.min(1, (x - center) / 0.5));
        return `${(x * width).toFixed(1)},${(height * (2 - lag * across ** 2)).toFixed(1)}`;
    });
    const cap = 4 * height;
    const points = [...edge, `${1.02 * width},${cap}`, `${-0.02 * width},${cap}`].join(' ');
    // Extend the old theme's mask past the viewport so scrolling and the
    // first and last frames never expose an edge of the mask image.
    const sigma = (feather / 2.5).toFixed(2);
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${4 * height}" viewBox="0 0 ${width} ${4 * height}"><defs><filter id="feather" x="0" y="0" width="100%" height="100%" filterUnits="userSpaceOnUse"><feGaussianBlur stdDeviation="0 ${sigma}"/></filter></defs><polygon points="${points}" fill="white" filter="url(#feather)"/></svg>`;
    return `url("data:image/svg+xml,${encodeURIComponent(svg)}")`;
}
