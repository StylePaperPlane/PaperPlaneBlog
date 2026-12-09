import {homeLensPoint} from './homeLensPoint';
import {createThemePreview} from './themePreview';

// Based on Liquid Glass UI's own light/dark theme transition in src/site/theme.ts.
const transition = {
    gather: 180,
    hold: 1.35,
    strike: 1.35,
    snap: 80,
    release: 220,
    run: 1300,
    tight: 28,
    curve: 0.12,
    alpha: 0.86,
    brightness: 1.15,
    dim: 1.15,
    swell: 0.15,
    tones: 0,
    soft: 1.65,
} as const;

const palettes = {
    dark: {a: [0.6845, 0.4668, 0.5485], b: [0.3523, 0.3275, 0.4449], c: [0.5, 0.5, 0.5], d: [0.8777, 0.2144, 0.525]},
    light: {a: [0.2145, 0.5587, 0.8347], b: [0.258, 0.2285, 0.173], c: [0.5, 0.5, 0.5], d: [0.3511, 0.9302, 0.6401]},
};

let renderer: ReturnType<typeof importRenderer> | undefined;
function importRenderer() {
    return import('./liquid-glass/glass-sweep');
}

export function warmThemeTransition() {
    renderer ??= importRenderer().catch(error => {
        renderer = undefined;
        throw error;
    });
    return renderer;
}

export function createThemeTransition(signal: AbortSignal, setLocked: (locked: boolean) => void) {
    let locked = false;

    function finish() {
        if (!locked) return;
        locked = false;
        if (!signal.aborted) setLocked(false);
    }

    async function play(dark: boolean, control: HTMLElement, commit: () => void) {
        let committed = false;
        const apply = () => {
            if (committed || signal.aborted) return;
            commit();
            committed = true;
        };
        try {
            const {playThemeBand} = await warmThemeTransition();
            if (signal.aborted) return;
            const source = control.closest<HTMLElement>('.frontRoot');
            if (source && playThemeBand({
                control, dark, lensPoint: homeLensPoint(control),
                tune: {...transition, palette: palettes[dark ? 'dark' : 'light']},
                signal,
                reveal(mask, start) {
                    const layer = createThemePreview(source, !dark, mask, start);
                    try {
                        apply();
                        return layer;
                    } catch (error) {
                        layer.remove();
                        throw error;
                    }
                },
                onFinish() {
                    apply();
                    finish();
                },
            })) return;
        } catch {
            // Applying the theme does not depend on the optional renderer.
        }
        if (signal.aborted) return;
        apply();
        finish();
    }

    return (dark: boolean, control: HTMLElement, commit: () => void) => {
        if (signal.aborted || locked) return false;
        if (document.hidden || matchMedia('(prefers-reduced-motion: reduce)').matches) {
            commit();
        } else {
            locked = true;
            setLocked(true);
            void play(dark, control, commit);
        }
        return true;
    };
}
