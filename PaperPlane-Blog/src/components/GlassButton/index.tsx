import {lazy, Suspense, useEffect, useRef, useState, type ButtonHTMLAttributes} from 'react';
import './index.sass';

const GlassLayer = lazy(() => import('../../features/theme-transition/liquid-glass/glass-layer'));

const touchViewport = '(hover: none), (pointer: coarse), (max-width: 760px)';
const touchOptics = {bendMode: 'bezel' as const, refraction: 1.8, rim: 1.1, shadow: 0.6};

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
    onlyWhileVisible?: boolean;
    material?: 'responsive' | 'clear';
};

export default function GlassButton({children, type = 'button', disabled, className, onlyWhileVisible = false, material = 'responsive', ...props}: Props) {
    const host = useRef<HTMLButtonElement>(null);
    const [visible, setVisible] = useState(() => typeof IntersectionObserver === 'undefined');
    const [useClearGlass, setUseClearGlass] = useState(() => material === 'clear' || matchMedia(touchViewport).matches);

    useEffect(() => {
        const media = matchMedia(touchViewport);
        const update = () => setUseClearGlass(material === 'clear' || media.matches);
        update();
        media.addEventListener('change', update);
        return () => media.removeEventListener('change', update);
    }, [material]);

    useEffect(() => {
        if (!onlyWhileVisible || !host.current || !('IntersectionObserver' in window)) return;
        const observer = new IntersectionObserver(([entry]) => setVisible(entry.isIntersecting));
        observer.observe(host.current);
        return () => observer.disconnect();
    }, [onlyWhileVisible]);

    return (
        <button {...props} ref={host} className={className ? `glassButton ${className}` : 'glassButton'} type={type} disabled={disabled} data-glass-host="" data-glass-tempo="quick" data-glass-material={useClearGlass ? 'clear' : 'tinted'}>
            {(!onlyWhileVisible || visible) && (
                <Suspense fallback={null}>
                    <GlassLayer material={useClearGlass ? 'clear' : 'tinted'} tint={0.46} blur={1.2} optics={useClearGlass ? touchOptics : undefined} pull={false}/>
                </Suspense>
            )}
            <span>{children}</span>
        </button>
    );
}
