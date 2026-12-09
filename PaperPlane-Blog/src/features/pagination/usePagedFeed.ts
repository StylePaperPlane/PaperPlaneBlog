import {useCallback, useEffect, useRef, useState} from 'react';

export type FeedPage<T> = {data: T[]; total: number; page: number; pageSize: number};
type State<T> = {items: T[]; total: number; page: number; loading: boolean; error: boolean};

// The loader owns filters and wire/view conversion. This hook owns only page
// lifecycle: append, synchronous double-click exclusion, cancellation and retry.
export function usePagedFeed<T>(loader: (page: number, signal: AbortSignal) => Promise<FeedPage<T>>, enabled = true) {
    const [state, setState] = useState<State<T>>({items: [], total: 0, page: 0, loading: true, error: false});
    const current = useRef<{controller: AbortController; busy: boolean; page: number} | null>(null);
    const load = useCallback(async (page: number, append: boolean) => {
        if (append && current.current?.busy) return;
        current.current?.controller.abort();
        const request = {controller: new AbortController(), busy: true, page: append ? current.current?.page ?? 0 : 0};
        current.current = request;
        setState(previous => ({...(append ? previous : {items: [], total: 0, page: 0}), loading: true, error: false}));
        try {
            const result = await loader(page, request.controller.signal);
            if (request.controller.signal.aborted || current.current !== request) return;
            request.page = result.page;
            setState(previous => ({items: append ? [...previous.items, ...result.data] : result.data, total: result.total, page: result.page, loading: false, error: false}));
        } catch {
            if (!request.controller.signal.aborted && current.current === request) setState(previous => ({...previous, loading: false, error: true}));
        } finally {
            if (current.current === request) request.busy = false;
        }
    }, [loader]);
    useEffect(() => {
        if (enabled) void load(1, false);
        else {current.current?.controller.abort();setState({items: [], total: 0, page: 0, loading: false, error: false});}
        return () => current.current?.controller.abort();
    }, [enabled, load]);
    const loadMore = useCallback(() => {void load((current.current?.page ?? 0) + 1, Boolean(current.current?.page));}, [load]);
    return {...state, hasMore: state.page > 0 && state.items.length < state.total, loadMore};
}
