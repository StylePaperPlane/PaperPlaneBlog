import workerUrl from './secureMediaWorker.ts?worker&url';
import type {MediaManifest} from '../model/types';
import type {SecureMediaWorkerMessage, WorkerAcknowledgement, SegmentKeyRequest, SegmentKeyResponse} from './protocol';
import {SecureMediaSessionError} from '../model/errors';
import {waitForServiceWorkerController} from './waitForController';

let pending: Promise<ServiceWorker> | undefined;
async function getController(): Promise<ServiceWorker> {
    if (!('serviceWorker' in navigator)) throw new SecureMediaSessionError('当前浏览器不支持安全媒体组件');
    pending ??= (async () => {
        const script = new URL(import.meta.env.DEV ? '/__secure-media-worker.js' : workerUrl, location.href).href;
        const registration = await navigator.serviceWorker.register(script, {scope: '/', type: 'classic'});
        await navigator.serviceWorker.ready;
        if (navigator.serviceWorker.controller?.scriptURL === script) return navigator.serviceWorker.controller;
        const result = waitForServiceWorkerController(navigator.serviceWorker, 15_000, controller => controller.scriptURL === script);
        registration.active?.postMessage({type: 'claim-media-clients'});
        return result;
    })().catch(error => {pending = undefined; throw error;});
    return pending;
}
export async function registerMediaLease(leaseId: string, manifest: MediaManifest, baseUrl: string, validForMs: number, signal: AbortSignal, key: (index: number, signal: AbortSignal) => Promise<CryptoKey>) {
    const worker = await getController();
    if (signal.aborted) throw signal.reason;
    const listener = (event: MessageEvent<SegmentKeyRequest>) => {
        if (event.source !== worker || event.data?.type !== 'media-segment-key' || event.data.leaseId !== leaseId) return;
        const port = event.ports[0];
        if (!port) return;
        const request = new AbortController();
        const cancel = () => request.abort(new DOMException('播放请求已取消', 'AbortError'));
        port.onmessage = cancel;
        signal.addEventListener('abort', cancel, {once: true});
        void key(event.data.index, request.signal).then(key => port.postMessage({ok: true, key} satisfies SegmentKeyResponse), error => port.postMessage({ok: false, error: error instanceof Error ? error.message : '分段授权失败'} satisfies SegmentKeyResponse)).finally(() => {signal.removeEventListener('abort', cancel); port.close();});
    };
    navigator.serviceWorker.addEventListener('message', listener);
    try {await acknowledge(worker, {type: 'register-media-lease', leaseId, manifest, baseUrl, validForMs}, signal);} catch (error) {
        navigator.serviceWorker.removeEventListener('message', listener); throw error;
    }
    return {
        segmentUrl: (index: number) => `/__media/${leaseId}/${index}.mp4`,
        renew: (validForMs: number) => worker.postMessage({type: 'renew-media-lease', leaseId, validForMs} satisfies SecureMediaWorkerMessage),
        release: () => {navigator.serviceWorker.removeEventListener('message', listener); worker.postMessage({type: 'release-media-lease', leaseId} satisfies SecureMediaWorkerMessage);},
    };
}
function acknowledge(worker: ServiceWorker, message: SecureMediaWorkerMessage, signal: AbortSignal): Promise<void> {
    return new Promise((resolve, reject) => {
        const channel = new MessageChannel();
        const finish = (error?: unknown) => {clearTimeout(timer); signal.removeEventListener('abort', abort); channel.port1.close(); if (error) reject(error); else resolve();};
        const abort = () => finish(signal.reason ?? new DOMException('已取消', 'AbortError'));
        const timer = setTimeout(() => finish(new Error('媒体组件响应超时')), 10_000);
        channel.port1.onmessage = (event: MessageEvent<WorkerAcknowledgement>) => finish(event.data.ok ? undefined : new Error(event.data.error));
        signal.addEventListener('abort', abort, {once: true});
        if (signal.aborted) abort(); else worker.postMessage(message, [channel.port2]);
    });
}
