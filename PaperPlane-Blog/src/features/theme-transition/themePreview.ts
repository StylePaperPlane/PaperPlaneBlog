import './themePreview.css';

const themeRoots = '.frontRoot, .frontHeader, .musicPlayer, [data-theme-portal]';
const inactiveContent = 'script, style, link, meta, base, iframe, object, embed, audio, video, canvas';

function copyGlassSurface(canvas: HTMLCanvasElement) {
    if (!canvas.parentElement?.matches('[data-glass-host][data-glass-ready]') ||
        !canvas.closest('[data-theme-preview-glass]') || !canvas.width || !canvas.height) return;

    // Keep the old lens pixels while the live lens redraws for the incoming theme.
    const copy = canvas.cloneNode(false) as HTMLCanvasElement;
    const context = copy.getContext('2d');
    if (!context) return;
    context.drawImage(canvas, 0, 0);
    return copy;
}

// Renders a temporary, inert copy in its own viewport. Only the live tree runs
// React, loads application data, or handles input. The browser lays out both trees.
export function createThemePreview(source: HTMLElement, dark: boolean, mask: string, start: number) {
    const viewport = document.createElement('div');
    viewport.dataset.themeSweep = '';
    viewport.setAttribute('aria-hidden', 'true');
    viewport.setAttribute('data-glass-skip', '');
    viewport.style.maskImage = mask;

    const copies = new WeakMap<Node, Node>();
    const sources = new Set<HTMLElement>();
    let capturingOldGlass = true;
    const documentScroll = () => {
        if (viewport.scrollLeft !== window.scrollX) viewport.scrollLeft = window.scrollX;
        if (viewport.scrollTop !== window.scrollY) viewport.scrollTop = window.scrollY;
    };

    function copyAttribute(from: Element, to: Element, name: string) {
        const value = from.getAttribute(name);
        if (name.startsWith('on') || name === 'autofocus' || name === 'data-glass-ready' || name === 'inert' ||
            from instanceof HTMLCanvasElement) return;
        if (value === null) to.removeAttribute(name);
        else if (name === 'id') to.id = `theme-preview-${value}`;
        else if (from instanceof HTMLInputElement && (name === 'name' || name === 'form')) to.setAttribute(name, `theme-preview-${value}`);
        else if (from instanceof SVGElement && (name === 'href' || name === 'xlink:href') && value.startsWith('#')) {
            to.setAttribute(name, `#theme-preview-${value.slice(1)}`);
        } else if (name === 'style' || from instanceof SVGElement) {
            to.setAttribute(name, value.replace(/url\(#([^\s)]+)\)/g, 'url(#theme-preview-$1)'));
        } else to.setAttribute(name, value);

        if (name === 'class') {
            if (from.matches(themeRoots)) to.classList.toggle('frontDark', dark);
            if (from.classList.contains('themeToggle')) to.classList.toggle('isDark', dark);
        }
    }

    function copyFormState(from: Node, to: Node) {
        if (from instanceof HTMLInputElement && to instanceof HTMLInputElement) {
            to.checked = from.checked;
            if (from.type === 'range') to.value = from.value;
        }
    }

    function copyNode(from: Node): Node {
        const existing = copies.get(from);
        if (existing) return existing;

        // Selected glass hosts get an inert bitmap. Other canvases and embeds stay live-only.
        let to: Node;
        if (!(from instanceof Element)) to = from.cloneNode(false);
        else if (capturingOldGlass && from instanceof HTMLCanvasElement) {
            to = copyGlassSurface(from) ?? document.createComment('rendered only by the live page');
        }
        else if (from.matches(inactiveContent)) to = document.createComment('rendered only by the live page');
        else if (from instanceof HTMLElement && from.localName.includes('-')) to = document.createElement('span');
        else to = document.createElementNS(from.namespaceURI, from.localName);
        copies.set(from, to);
        if (from instanceof Element && to instanceof Element) {
            for (const name of from.getAttributeNames()) copyAttribute(from, to, name);
            copyFormState(from, to);
            for (const child of from.childNodes) {
                const copy = copyNode(child);
                if (copy instanceof HTMLCanvasElement) to.setAttribute('data-glass-ready', '');
                to.appendChild(copy);
            }
        }
        return to;
    }

    function syncSources() {
        const current = new Set([source, ...Array.from(document.body.children).filter(
            (element): element is HTMLElement => element instanceof HTMLElement && element.hasAttribute('data-theme-portal'),
        )]);
        for (const element of sources) {
            if (current.has(element)) continue;
            const copy = copies.get(element);
            if (copy instanceof Element) copy.remove();
            sources.delete(element);
        }
        observer.disconnect();
        observer.observe(document.body, {childList: true});
        for (const element of current) {
            if (!sources.has(element)) {
                sources.add(element);
                const copy = copyNode(element);
                if (copy instanceof HTMLElement) copy.inert = true;
                viewport.appendChild(copy);
            }
            observer.observe(element, {subtree: true, childList: true, attributes: true, characterData: true});
        }
    }

    const observer = new MutationObserver(records => {
        for (const {type, target, attributeName} of records) {
            const copy = copies.get(target);
            if (type === 'attributes' && target instanceof Element && copy instanceof Element && attributeName) {
                copyAttribute(target, copy, attributeName);
                copyFormState(target, copy);
            } else if (type === 'characterData' && copy) {
                copy.nodeValue = target.nodeValue;
            } else if (type === 'childList' && copy instanceof Element) {
                let cursor = copy.firstChild;
                for (const child of target.childNodes) {
                    const next = copyNode(child);
                    if (next !== cursor) copy.insertBefore(next, cursor);
                    else cursor = cursor.nextSibling;
                }
                while (cursor) {
                    const next = cursor.nextSibling;
                    copy.removeChild(cursor);
                    cursor = next;
                }
            }
        }
        if (records.some(record => record.target === document.body)) syncSources();
    });

    function syncScroll(event: Event) {
        if (event.target === document || event.target === window) documentScroll();
        else if (event.target instanceof Element) {
            const copy = copies.get(event.target);
            if (copy instanceof Element) copy.scrollTo(event.target.scrollLeft, event.target.scrollTop);
        }
    }

    function syncInput(event: Event) {
        if (!(event.target instanceof Node)) return;
        const copy = copies.get(event.target);
        if (copy) copyFormState(event.target, copy);
    }

    function move(front: number) {
        // A 400%-tall mask travels in viewport space while its contents scroll.
        documentScroll();
        viewport.style.maskPosition = `0px ${(2 - front) * 100 / 3}%`;
    }

    function remove() {
        observer.disconnect();
        window.removeEventListener('scroll', syncScroll, true);
        window.removeEventListener('input', syncInput, true);
        window.removeEventListener('change', syncInput, true);
        viewport.remove();
    }

    try {
        move(start);
        syncSources();
        capturingOldGlass = false;
        document.body.appendChild(viewport);
        documentScroll();
        for (const element of sources) {
            for (const node of element.querySelectorAll('*')) {
                const copy = copies.get(node);
                if (copy instanceof Element && (node.scrollLeft || node.scrollTop)) copy.scrollTo(node.scrollLeft, node.scrollTop);
            }
            for (const animation of element.getAnimations({subtree: true})) {
                const effect = animation.effect;
                if (!(effect instanceof KeyframeEffect) || !effect.target || !(animation instanceof CSSAnimation)) continue;
                const copy = copies.get(effect.target);
                if (!(copy instanceof Element)) continue;
                const match = copy.getAnimations().find(item => item instanceof CSSAnimation && item.animationName === animation.animationName);
                if (match) match.currentTime = animation.currentTime;
            }
        }
        window.addEventListener('scroll', syncScroll, {capture: true, passive: true});
        window.addEventListener('input', syncInput, true);
        window.addEventListener('change', syncInput, true);
    } catch (error) {
        remove();
        throw error;
    }
    return {move, remove};
}
