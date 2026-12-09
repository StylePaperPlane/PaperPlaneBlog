import {afterEach, expect, it, vi} from 'vitest';
import {AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig} from 'axios';
import http from '../../apis/axios';
import {cancelAccessVerification, completeAccessVerification, getAccessState} from './controller';

const originalAdapter = http.defaults.adapter;
const failure = {reason: 'bulk_reading_detected', retryAfter: 0, verificationRequired: true};
function deny(config: InternalAxiosRequestConfig, data = failure, status = 403): never {
    throw new AxiosError('denied', 'ERR_BAD_RESPONSE', config, undefined, {status, statusText: 'Forbidden', config, headers: {}, data});
}
afterEach(() => {cancelAccessVerification(); http.defaults.adapter = originalAdapter; localStorage.clear();});
it('retries only failed public reads once, sharing one challenge and retaining admin login', async () => {
    localStorage.setItem('core2AdminToken', 'existing-login');
    const counts = new Map<string, number>();
    const adapter: AxiosAdapter = async config => {
        const url = config.url || '';
        const count = (counts.get(url) || 0) + 1; counts.set(url, count);
        if (count === 1) deny(config);
        return {status: 200, statusText: 'OK', headers: {}, config, data: {data: url}};
    };
    http.defaults.adapter = adapter;
    const reads = Promise.all([http.get('/api/v2/notes/1'), http.get('/api/v2/categories')]);
    await vi.waitFor(() => expect(getAccessState()?.kind).toBe('challenge'));
    completeAccessVerification();
    await expect(reads).resolves.toHaveLength(2);
    expect(counts.get('/api/v2/notes/1')).toBe(2);
    expect(localStorage.getItem('core2AdminToken')).toBe('existing-login');
});
it('never replays a write and does not prompt indefinitely when a retry is denied', async () => {
    const adapter = vi.fn(async (config: InternalAxiosRequestConfig) => deny(config));
    http.defaults.adapter = adapter;
    await expect(http.post('/api/v2/admin/notes', {noteTitle: 'test'})).rejects.toThrow('denied');
    expect(adapter).toHaveBeenCalledTimes(1);
    cancelAccessVerification(); adapter.mockClear();
    const read = http.get('/api/v2/notes/1');
    const rejected = expect(read).rejects.toThrow('denied');
    await vi.waitFor(() => expect(getAccessState()?.kind).toBe('challenge'));
    completeAccessVerification();
    await rejected;
    expect(adapter).toHaveBeenCalledTimes(2);
    expect(getAccessState()?.kind).toBe('cooldown');
});
it('surfaces server cooling and outage without deleting a login or retrying automatically', async () => {
    localStorage.setItem('core2AdminToken', 'existing-login');
    http.defaults.adapter = async config => deny(config, {reason: 'reader_protection_unavailable', retryAfter: 5, verificationRequired: false}, 503);
    await expect(http.get('/api/v2/notes')).rejects.toThrow();
    expect(getAccessState()).toMatchObject({kind: 'unavailable', retryAfter: 5});
    expect(localStorage.getItem('core2AdminToken')).toBe('existing-login');
});
