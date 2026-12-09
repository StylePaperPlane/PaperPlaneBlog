import type {MediaManifest} from '../model/types';
import {fragmentPayload, mediaSourceTransport} from './mp4';

interface Options {
    manifest: MediaManifest;
    init: ArrayBuffer;
    segmentUrl(index: number): string;
    authorizeSeek(index: number): Promise<void>;
    fail(error: unknown): void;
    signal: AbortSignal;
}
/** Owns bounded decoded buffering, append ordering and generation cancellation. */
export function createSegmentedMediaSource(options: Options) {
    if (!('MediaSource' in window)) throw new Error('当前浏览器不支持分段媒体播放');
    const transport = mediaSourceTransport(options.manifest.audioFormat, mime => MediaSource.isTypeSupported(mime));
    const media = new MediaSource(), url = URL.createObjectURL(media);
    let audio: HTMLAudioElement | undefined, buffer: SourceBuffer | undefined;
    let cursor = 0, generation = 0, released = false;
    let pending = new AbortController();
    let pump: Promise<void> | undefined;
    let resolveReady: () => void = () => undefined, rejectReady: (error: unknown) => void = () => undefined;
    const ready = new Promise<void>((resolve, reject) => {resolveReady = resolve; rejectReady = reject;});
    void ready.catch(() => undefined);
    const release = () => {
        if (released) return;
        released = true;
        const reason = new DOMException('播放已释放', 'AbortError');
        rejectReady(reason); pending.abort(reason);
        options.signal.removeEventListener('abort', release);
        if (buffer?.updating) {try {buffer.abort();} catch { /* Already detached. */ }}
        if (media.readyState === 'open') {try {media.endOfStream('network');} catch { /* Detachment releases buffers. */ }}
        URL.revokeObjectURL(url);
    };
    options.signal.addEventListener('abort', release, {once: true});
    if (options.signal.aborted) release();
    const fail = (error: unknown) => {if (!released && !pending.signal.aborted) {rejectReady(error); options.fail(error);}};
    const append = async (index: number, signal: AbortSignal) => {
        const response = await fetch(options.segmentUrl(index), {signal, cache: 'no-store'});
        if (!response.ok) throw new Error('分段播放授权或网络读取失败，请重新播放');
        const bytes = fragmentPayload(await response.arrayBuffer(), transport.rawMp3);
        if (signal.aborted || !buffer) throw new DOMException('播放已取消', 'AbortError');
        if (transport.rawMp3) buffer.timestampOffset = options.manifest.segments[index].decodeStartMs / 1000;
        await update(buffer, () => buffer!.appendBuffer(bytes), signal);
    };
    const fill = async (position: number, signal: AbortSignal) => {
        while (cursor < options.manifest.segments.length && options.manifest.segments[cursor].startMs <= position * 1000) {
            const index = cursor; await append(index, signal); cursor = index + 1;
        }
    };
    const run = async (epoch: number, signal: AbortSignal) => {
        while (!released && generation === epoch && !signal.aborted && cursor < options.manifest.segments.length) {
            const segment = options.manifest.segments[cursor];
            if (segment.endMs <= ((audio?.currentTime ?? 0) + 12) * 1000 || !cursor) {
                const index = cursor; await append(index, signal); cursor = index + 1;
                if (audio && buffer && audio.currentTime > 18 && buffer.buffered.length && buffer.buffered.start(0) < audio.currentTime - 12) {
                    await update(buffer, () => buffer!.remove(0, audio!.currentTime - 6), signal);
                }
            } else {await pause(200, signal);}
        }
        if (!released && generation === epoch && cursor === options.manifest.segments.length && media.readyState === 'open' && !buffer?.updating) media.endOfStream();
    };
    media.addEventListener('sourceopen', () => {
        if (released) return;
        try {
            buffer = media.addSourceBuffer(transport.mime);
            buffer.appendWindowStart = 0;
            buffer.appendWindowEnd = options.manifest.durationMs / 1000;
            media.duration = options.manifest.durationMs / 1000;
            const signal = pending.signal;
            pump = (async () => {
                if (!transport.rawMp3) await update(buffer!, () => buffer!.appendBuffer(options.init), signal);
                await append(0, signal); cursor = 1; resolveReady();
                await run(generation, signal);
            })().catch(fail);
        } catch (error) {fail(error);}
    }, {once: true});
    return {
        url, ready,
        attach: (element: HTMLAudioElement) => {audio = element;},
        seek: async (seconds: number): Promise<number> => {
            await ready;
            if (!buffer || !audio || released) throw new Error('播放已停止');
            const wasPlaying = !audio.paused; audio.pause();
            generation += 1; pending.abort(new DOMException('定位已更新', 'AbortError'));
            if (buffer.updating) buffer.abort();
            await pump;
            pending = new AbortController(); const signal = pending.signal;
            const index = Math.max(0, options.manifest.segments.findIndex(segment => segment.endMs > seconds * 1000) - 1);
            try {
                await options.authorizeSeek(index);
                if (buffer.buffered.length) await update(buffer, () => buffer!.remove(0, options.manifest.durationMs / 1000 + 1), signal);
                cursor = index;
                await fill(seconds + 0.05, signal);
                audio.currentTime = seconds;
                pump = run(generation, signal).catch(fail);
                if (wasPlaying) await audio.play();
                return seconds;
            } catch (error) {fail(error); throw error;}
        },
        release,
    };
}
function update(buffer: SourceBuffer, operation: () => void, signal: AbortSignal): Promise<void> {
    return new Promise((resolve, reject) => {
        const timer = setTimeout(() => finish(new Error('分段音频处理超时')), 8_000);
        const finish = (error?: unknown) => {clearTimeout(timer); buffer.removeEventListener('updateend', done); buffer.removeEventListener('error', failed); signal.removeEventListener('abort', aborted); if (error) reject(error); else resolve();};
        const done = () => finish(), failed = () => finish(new Error('分段音频解码失败')), aborted = () => finish(signal.reason);
        buffer.addEventListener('updateend', done, {once: true}); buffer.addEventListener('error', failed, {once: true}); signal.addEventListener('abort', aborted, {once: true});
        if (signal.aborted) {aborted(); return;}
        try {operation();} catch (error) {finish(error);}
    });
}
function pause(ms: number, signal: AbortSignal): Promise<void> {
    return new Promise((resolve, reject) => {
        const timer = setTimeout(() => {signal.removeEventListener('abort', abort); resolve();}, ms);
        const abort = () => {clearTimeout(timer); signal.removeEventListener('abort', abort); reject(signal.reason);};
        signal.addEventListener('abort', abort, {once: true}); if (signal.aborted) abort();
    });
}
