import {useLayoutEffect, useRef} from 'react';
import {Link} from 'react-router-dom';
import NavigationItemContent from './NavigationItemContent';
import {navigationItems} from './navigationItems';

export default function DesktopNavigation({activePath}: {activePath?: string}) {
    const list = useRef<HTMLUListElement>(null);

    useLayoutEffect(() => {
        const element = list.current;
        if (!element) return;
        const update = () => {
            const selected = element.querySelector<HTMLLIElement>('.active');
            if (!selected || selected.offsetWidth === 0) return;
            element.style.setProperty('--nav-indicator-x', `${selected.offsetLeft + 14}px`);
            element.style.setProperty('--nav-indicator-width', `${selected.offsetWidth - 28}px`);
        };
        update();
        const observer = new ResizeObserver(update);
        observer.observe(element);
        for (const item of element.children) observer.observe(item);
        return () => observer.disconnect();
    }, [activePath]);

    return (
        <nav className="headBar" aria-label="主导航">
            <ul ref={list} data-has-current={Boolean(activePath)}>
                {navigationItems.map(item => (
                    <li key={item.path} className={item.path === activePath ? 'active' : undefined}>
                        <Link to={item.path} aria-current={item.path === activePath ? 'page' : undefined}>
                            <NavigationItemContent iconPath={item.iconPath} label={item.label}/>
                        </Link>
                    </li>
                ))}
            </ul>
        </nav>
    );
}
