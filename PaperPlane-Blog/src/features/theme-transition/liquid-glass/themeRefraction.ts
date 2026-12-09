const svgNS = 'http://www.w3.org/2000/svg';
const fieldSize = 96;
let displacementImage: string | undefined;

function image() {
    if (displacementImage) return displacementImage;
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = fieldSize;
    const context = canvas.getContext('2d');
    if (!context) return;
    const map = context.createImageData(fieldSize, fieldSize);
    for (let y = 0; y < fieldSize; y++) {
        for (let x = 0; x < fieldSize; x++) {
            const dx = (x + 0.5) * 2 / fieldSize - 1;
            const dy = (y + 0.5) * 2 / fieldSize - 1;
            const radius = Math.hypot(dx, dy);
            const bend = Math.max(0, 1 - radius * radius) ** 2;
            const i = (y * fieldSize + x) * 4;
            map.data[i] = Math.round(128 - dx * bend * 112);
            map.data[i + 1] = Math.round(128 - dy * bend * 112);
            map.data[i + 3] = 255;
        }
    }
    context.putImageData(map, 0, 0);
    displacementImage = canvas.toDataURL();
    return displacementImage;
}

let filterSequence = 0;

/** A soft lens over the composite that the browser has already painted. */
export function createThemeRefraction(point: {x: number; y: number}, radius: number) {
    const diameter = Math.round(radius * 2);
    const texture = image();
    if (!texture || !CSS.supports('backdrop-filter', 'url(#paperplane-refraction)')) return;
    // Chromium currently renders SVG displacement in a backdrop. Other
    // engines use a light native blur on the same softly masked region.
    const displacementSupported = /\b(?:HeadlessChrome|Chrome|Chromium)\/\d/.test(navigator.userAgent);
    const id = `paperplane-refraction-${++filterSequence}`;
    const definitions = document.createElementNS(svgNS, 'svg');
    definitions.setAttribute('aria-hidden', 'true');
    definitions.setAttribute('width', '0');
    definitions.setAttribute('height', '0');
    definitions.style.position = 'fixed';

    const filter = document.createElementNS(svgNS, 'filter');
    filter.id = id;
    for (const [key, value] of Object.entries({
        filterUnits: 'objectBoundingBox', primitiveUnits: 'userSpaceOnUse', x: '0', y: '0',
        width: '100%', height: '100%', 'color-interpolation-filters': 'sRGB',
    })) filter.setAttribute(key, value);
    const field = document.createElementNS(svgNS, 'feImage');
    for (const [key, value] of Object.entries({
        href: texture, x: '0', y: '0', width: String(diameter), height: String(diameter),
        preserveAspectRatio: 'none', result: 'field',
    })) field.setAttribute(key, value);
    const displacement = document.createElementNS(svgNS, 'feDisplacementMap');
    for (const [key, value] of Object.entries({
        in: 'SourceGraphic', in2: 'field', xChannelSelector: 'R', yChannelSelector: 'G', scale: '0',
    })) displacement.setAttribute(key, value);
    filter.append(field, displacement);
    definitions.append(filter);

    const lens = document.createElement('div');
    lens.dataset.themeRefraction = '';
    lens.setAttribute('aria-hidden', 'true');
    Object.assign(lens.style, {
        position: 'fixed', zIndex: '2147482999', pointerEvents: 'none',
        left: `${Math.round(point.x - radius)}px`, top: `${Math.round(point.y - radius)}px`,
        width: `${diameter}px`, height: `${diameter}px`,
        maskImage: 'radial-gradient(closest-side, black 12%, rgba(0,0,0,.92) 40%, transparent 99%)',
        opacity: '0',
        backdropFilter: displacementSupported ? `url(#${id})` : 'blur(1.5px)',
    });
    if (displacementSupported) document.body.append(definitions);
    document.body.append(lens);

    function remove() {
        definitions.remove();
        lens.remove();
    }
    return {
        set(strength: number) {
            if (displacementSupported) displacement.setAttribute('scale', String(Math.round(diameter * 0.15 * strength)));
            lens.style.opacity = strength.toFixed(4);
        },
        remove,
    };
}
