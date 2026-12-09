import {useEffect, useRef, useState} from 'react';
import {flushSync} from 'react-dom';
import {createThemeTransition, warmThemeTransition} from './animateThemeChange';

const STORAGE_KEY = 'isDarkMode';

function readThemeMode() {
    try {
        return localStorage.getItem(STORAGE_KEY) === 'true';
    } catch {
        return false;
    }
}

export function useThemeMode() {
    const [isDark, setIsDark] = useState(readThemeMode);
    const [locked, setLocked] = useState(false);
    const requested = useRef(isDark);
    const animation = useRef<ReturnType<typeof createThemeTransition> | null>(null);

    useEffect(() => {
        const lifetime = new AbortController();
        animation.current = createThemeTransition(lifetime.signal, setLocked);
        return () => {
            lifetime.abort();
            animation.current = null;
        };
    }, []);

    useEffect(() => {
        if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
        const warm = () => {void warmThemeTransition().then(module => module.warmThemeBand()).catch(() => {});};
        const idle = window.requestIdleCallback?.(warm, {timeout: 1500});
        if (idle !== undefined) return () => window.cancelIdleCallback(idle);
        const timer = window.setTimeout(warm, 1000);
        return () => window.clearTimeout(timer);
    }, []);

    const toggle = (control: HTMLElement) => {
        const next = !requested.current;
        const accepted = animation.current?.(next, control, () => {
            // Apply the new theme before the next frame moves the wave.
            flushSync(() => {
                setIsDark(next);
                try {
                    localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
                } catch {
                    // Theme switching still works when browser storage is unavailable.
                }
                window.dispatchEvent(new CustomEvent('theme-mode-change', {detail: {isDarkMode: next}}));
            });
        });
        if (accepted) requested.current = next;
    };

    return {isDark, locked, toggle};
}
