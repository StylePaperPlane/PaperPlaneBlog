import type {MusicTrack} from '../../../interface/MusicType';
import {AudioSourceError, type PreparedAudioSource} from '../../music-player/model/types';
import {assertSecureTrack} from '../model/types';
import {getDeviceIdentity} from '../identity/deviceIdentity';
import {mediaBaseUrl} from '../api/client';
import {createLease, renewLease, seekLease, segmentKey, releaseLease} from './leaseApi';
import {registerMediaLease} from '../worker/client';
import {decodeBase64Url} from './segmentCrypto';
import {createSegmentedMediaSource} from './mediaSource';
import {sha256Hex, boundedFetch} from './verifiedFetch';

export async function prepareTrackPlayback(track: MusicTrack, parent: AbortSignal): Promise<PreparedAudioSource> {
    assertSecureTrack(track);
    const abort = new AbortController();
    const cancel = () => abort.abort(parent.reason);
    parent.addEventListener('abort', cancel, {once: true}); if (parent.aborted) cancel();
    let ended = false, audio: HTMLAudioElement | undefined;
    let worker: Awaited<ReturnType<typeof registerMediaLease>> | undefined;
    let source: ReturnType<typeof createSegmentedMediaSource> | undefined;
    let lease: Awaited<ReturnType<typeof createLease>> | undefined;
    let watchdog: ReturnType<typeof setInterval> | undefined, renewal: ReturnType<typeof setInterval> | undefined;
    let rejectCompleted: (error: Error) => void = () => undefined;
    const completed = new Promise<void>((_, reject) => {rejectCompleted = reject;}); void completed.catch(() => undefined);
    const release = () => {
        if (ended) return;
        ended = true; abort.abort(); parent.removeEventListener('abort', cancel);
        clearInterval(watchdog); clearInterval(renewal); worker?.release(); source?.release();
        if (lease) void releaseLease(lease.leaseId).catch(() => undefined);
    };
    const fail = (error: unknown) => {
        if (ended) return;
        audio?.pause(); audio?.removeAttribute('src'); audio?.load();
        rejectCompleted(new AudioSourceError(error instanceof Error ? error.message : '播放授权已停止', false)); release();
    };
    try {
        lease = await createLease(track.assetId, abort.signal);
        let deadline = lease.requestedAt + lease.expiresAt - lease.serverTime;
        const identity = await getDeviceIdentity();
        const bytes = await boundedFetch(track.manifestUrl, 2 * 1024 * 1024, abort.signal);
        if (await sha256Hex(bytes) !== track.manifestSha256) throw new Error('媒体清单完整性校验失败');
        const manifest = JSON.parse(new TextDecoder().decode(bytes)) as typeof lease.manifest;
        if (manifest.protocol !== 'PPM2' || manifest.container !== 'fmp4' || manifest.assetId !== lease.assetId || manifest.assetVersion !== lease.assetVersion || manifest.audioFormat !== track.audioFormat || !Array.isArray(manifest.segments) || manifest.segments.length > 8_000) throw new Error('媒体清单与播放租约不一致');
        lease.manifest = manifest;
        const init = await boundedFetch(new URL(manifest.initPath, `${mediaBaseUrl.replace(/\/$/, '')}/`).href, 1024 * 1024, abort.signal);
        if (init.byteLength !== manifest.initSize || await sha256Hex(init) !== manifest.initSha256) throw new Error('媒体初始化信息校验失败');
        worker = await registerMediaLease(lease.leaseId, manifest, mediaBaseUrl, deadline - performance.now(), abort.signal, async (index, requestSignal) => {
            try {
                if (!lease || ended || performance.now() >= deadline) throw new Error('播放租约已到期');
                const grant = await segmentKey(lease.leaseId, index, requestSignal);
                const wrapped = grant.keys.find(key => key.index === index);
                if (!wrapped || grant.assetVersion !== lease.assetVersion) throw new Error('分段密钥版本不一致');
                return await crypto.subtle.unwrapKey('raw', decodeBase64Url(wrapped.wrappedKey), identity.privateKey, {name: 'RSA-OAEP'}, {name: 'AES-GCM', length: 256}, false, ['decrypt']);
            } catch (error) {if (!requestSignal.aborted) fail(error); throw error;}
        });
        source = createSegmentedMediaSource({manifest, init, segmentUrl: worker.segmentUrl, signal: abort.signal, fail,
            authorizeSeek: async index => {if (!lease) throw new Error('租约已释放'); lease = await seekLease(lease.leaseId, index, abort.signal);},
        });
        watchdog = setInterval(() => {if (performance.now() >= deadline) fail(new Error('播放租约到期，请检查网络后重新播放'));}, 250);
        let renewing = false;
        renewal = setInterval(() => {
            if (renewing || ended || !lease) return;
            renewing = true;
            void renewLease(lease.leaseId, abort.signal).then(next => {
                if (ended || next.assetVersion !== lease?.assetVersion) return;
                deadline = next.requestedAt + next.expiresAt - next.serverTime; worker?.renew(deadline - performance.now());
            }).catch(fail).finally(() => {renewing = false;});
        }, 10_000);
        const result = source;
        return {url: result.url, leaseId: lease.leaseId, ready: result.ready, completed, release,
            attach: element => {audio = element; result.attach(element);}, seek: seconds => result.seek(seconds)};
    } catch (error) {
        release(); throw new AudioSourceError(error instanceof Error ? error.message : '安全播放初始化失败', false);
    }
}
