import {mediaClient} from '../api/client';
import {timed} from '../api/request';
import {accessError, playbackHeaders, withPlaybackChallenge} from '../api/playback';
import {ensurePlaybackSession, invalidatePlaybackSession} from '../session/playbackSession';
import type {PlaybackLease, SegmentKeyGrant} from '../model/types';
export type TimedPlaybackLease = PlaybackLease & {requestedAt: number};

export async function createLease(assetId: string, signal: AbortSignal): Promise<TimedPlaybackLease> {
    await ensurePlaybackSession(signal);
    const request = () => timed(signal, async requestSignal => {
        const requestedAt = performance.now();
        const result = await mediaClient.POST('/v2/playback/leases', {body: {assetId}, signal: requestSignal, headers: await playbackHeaders()});
        if (!result.data) throw accessError(result.response.status, result.error);
        return {...result.data.data, requestedAt};
    });
    try {return await withPlaybackChallenge(request, signal);} catch (error) {
        if (error instanceof Error && 'status' in error && error.status === 401) invalidatePlaybackSession();
        throw error;
    }
}
export async function renewLease(id: string, signal: AbortSignal): Promise<TimedPlaybackLease> {
    return timed(signal, async requestSignal => {
        const requestedAt = performance.now();
        const result = await mediaClient.POST('/v2/playback/leases/{id}/renew', {params: {path: {id}}, headers: await playbackHeaders(), signal: requestSignal});
        if (!result.data) throw accessError(result.response.status, result.error);
        return {...result.data.data, requestedAt};
    });
}
export async function seekLease(id: string, index: number, signal: AbortSignal): Promise<TimedPlaybackLease> {
    return timed(signal, async requestSignal => {
        const requestedAt = performance.now();
        const result = await mediaClient.POST('/v2/playback/leases/{id}/seek', {params: {path: {id}}, body: {index}, headers: await playbackHeaders(), signal: requestSignal});
        if (!result.data) throw accessError(result.response.status, result.error);
        return {...result.data.data, requestedAt};
    });
}
export async function segmentKey(id: string, start: number, signal: AbortSignal): Promise<SegmentKeyGrant> {
    return timed(signal, async requestSignal => {
        const result = await mediaClient.POST('/v2/playback/leases/{id}/keys', {params: {path: {id}}, body: {start, count: 1}, headers: await playbackHeaders(), signal: requestSignal});
        if (!result.data) throw accessError(result.response.status, result.error);
        return result.data.data;
    });
}
export async function releaseLease(id: string): Promise<void> {
    const headers = await playbackHeaders();
    await timed(new AbortController().signal, signal => mediaClient.DELETE('/v2/playback/leases/{id}', {params: {path: {id}}, headers, signal}));
}
