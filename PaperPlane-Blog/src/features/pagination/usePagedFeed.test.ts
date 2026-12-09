import {act, cleanup, renderHook, waitFor} from '@testing-library/react';
import {afterEach, expect, it, vi} from 'vitest';
import {usePagedFeed, type FeedPage} from './usePagedFeed';

afterEach(cleanup);
function pageOf(page: number, total = 105): FeedPage<number> {
    return {data: Array.from({length: Math.max(0, Math.min(20, total - (page - 1) * 20))}, (_, i) => (page - 1) * 20 + i + 1), total, page, pageSize: 20};
}
it('loads all 105 records, blocks repeated clicks, and stops at the last page', async () => {
    const loader = vi.fn(async (page: number) => pageOf(page));
    const {result} = renderHook(() => usePagedFeed(loader));
    await waitFor(() => expect(result.current.items).toHaveLength(20));
    for (let page = 2; page <= 6; page++) {
        act(() => {result.current.loadMore(); result.current.loadMore();});
        await waitFor(() => expect(result.current.page).toBe(page));
    }
    expect(result.current.items).toEqual(Array.from({length: 105}, (_, i) => i + 1));
    expect(result.current.hasMore).toBe(false);
    expect(loader.mock.calls.map(([page]) => page)).toEqual([1, 2, 3, 4, 5, 6]);
});
it('retries the failed page without advancing or discarding previously loaded rows', async () => {
    let failed = false;
    const loader = vi.fn(async (page: number) => {if (page === 2 && !failed) {failed = true; throw Error('offline');} return pageOf(page);});
    const {result} = renderHook(() => usePagedFeed(loader));
    await waitFor(() => expect(result.current.page).toBe(1));
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.error).toBe(true));
    expect(result.current.items).toHaveLength(20);
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.page).toBe(2));
    expect(result.current.items).toHaveLength(40);
    expect(loader.mock.calls.map(([page]) => page)).toEqual([1, 2, 2]);
});
it('cancels old filters and ignores an outdated response even if its loader ignores cancellation', async () => {
    let finishOld!: (page: FeedPage<number>) => void;
    let oldSignal: AbortSignal | undefined;
    const oldLoader = vi.fn((_page: number, signal: AbortSignal) => {oldSignal = signal; return new Promise<FeedPage<number>>(resolve => {finishOld = resolve;});});
    const nextLoader = vi.fn(async () => ({data: [999], total: 1, page: 1, pageSize: 20}));
    const initialProps: {loader: (page: number, signal: AbortSignal) => Promise<FeedPage<number>>} = {loader: oldLoader};
    const {result, rerender} = renderHook(({loader}) => usePagedFeed(loader), {initialProps});
    rerender({loader: nextLoader});
    await waitFor(() => expect(result.current.items).toEqual([999]));
    expect(oldSignal?.aborted).toBe(true);
    await act(async () => {finishOld(pageOf(1));});
    expect(result.current.items).toEqual([999]);
});
