import {useLayoutEffect, useState, type RefObject} from 'react';

type Entry = {id: string; text: string; depth: number};
const HEADING_SELECTOR = 'h1, h2, h3, h4, h5, h6';

export default function ArticleContents({content, articleKey}: {content: RefObject<HTMLDivElement>; articleKey: string}) {
    const [entries, setEntries] = useState<Entry[]>([]);
    const [active, setActive] = useState<string>();

    useLayoutEffect(() => {
        const headings = Array.from(content.current?.querySelectorAll<HTMLHeadingElement>(HEADING_SELECTOR) ?? []);
        const levels = headings.map(heading => Number(heading.tagName[1]));
        const firstLevel = Math.min(...levels);
        const visible = headings.flatMap((heading, index) => {
            const depth = levels[index] - firstLevel;
            if (depth >= 3 || !heading.textContent?.trim()) return [];
            heading.id ||= `heading-${index}`;
            return [{heading, entry: {id: heading.id, text: heading.innerText.trim(), depth}}];
        });
        setEntries(visible.map(({entry}) => entry));

        let frame = 0;
        const updateActive = () => {
            let lastPassed: string | undefined;
            for (const {heading, entry} of visible) {
                if (heading.getBoundingClientRect().top <= 102) lastPassed = entry.id;
            }
            setActive(lastPassed);
        };
        const onScroll = () => {
            cancelAnimationFrame(frame);
            frame = requestAnimationFrame(updateActive);
        };
        frame = requestAnimationFrame(() => {
            const hash = window.location.hash.slice(1);
            visible.find(({entry}) => encodeURIComponent(entry.id) === hash || entry.id === hash)?.heading.scrollIntoView();
            updateActive();
        });
        window.addEventListener('scroll', onScroll, {passive: true});
        window.addEventListener('resize', onScroll);
        return () => {
            cancelAnimationFrame(frame);
            window.removeEventListener('scroll', onScroll);
            window.removeEventListener('resize', onScroll);
        };
    }, [articleKey, content]);

    if (entries.length === 0) return null;
    return (
        <nav className="readSideCard readTocCard" aria-labelledby="article-contents-title">
            <div className="readTocTitle" id="article-contents-title">目录</div>
            <ul className="readTocList">
                {entries.map(({id, text, depth}) => (
                    <li key={id} data-depth={depth}>
                        <a href={`#${encodeURIComponent(id)}`} aria-current={active === id ? 'location' : undefined}>{text}</a>
                    </li>
                ))}
            </ul>
        </nav>
    );
}
