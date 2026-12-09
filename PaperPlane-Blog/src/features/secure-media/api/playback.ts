import {mediaClient} from './client';
import {getDeviceIdentity} from '../identity/deviceIdentity';
import {solvePlaybackChallenge} from '../risk/solveChallenge';
import {SecureMediaSessionError} from '../model/errors';
import type {RiskDecision} from '../model/types';
import {timed} from './request';

export class PlaybackAccessError extends SecureMediaSessionError {
    constructor(message: string, readonly status: number, readonly decision?: RiskDecision) {super(message);}
}
export async function playbackHeaders() {return {'x-media-fingerprint': (await getDeviceIdentity()).fingerprintSha256};}
export function accessError(status: number, payload: unknown): PlaybackAccessError {
    const problem = payload as {decision?: RiskDecision} | undefined;
    const decision = problem?.decision;
    const text = decision?.action === 'challenge_required' ? '请完成播放安全验证'
        : decision?.action === 'blocked' ? '当前设备已被限制播放，请联系管理员'
        : decision?.action === 'cooldown' ? `播放请求过于频繁，请在 ${decision.retryAt ? new Date(decision.retryAt).toLocaleTimeString() : '稍后'}重试`
        : status === 410 ? '播放已撤销、被其他标签页接管或歌曲已下架'
        : status === 401 ? '播放会话已失效，请重新播放'
        : '播放服务暂时不可用，请检查网络后重试';
    return new PlaybackAccessError(text, status, decision);
}
export async function withPlaybackChallenge<T>(request: () => Promise<T>, signal: AbortSignal): Promise<T> {
    try {return await request();} catch (error) {
        if (!(error instanceof PlaybackAccessError) || error.decision?.action !== 'challenge_required' || !error.decision.challengeId) throw error;
        const challengeId = error.decision.challengeId;
        const token = await solvePlaybackChallenge(challengeId, signal);
        const headers = await playbackHeaders();
        const result = await timed(signal, requestSignal => mediaClient.POST('/v2/playback/challenges/verify', {body: {challengeId, token}, headers, signal: requestSignal}));
        if (!result.data) throw accessError(result.response.status, result.error);
        return request();
    }
}
