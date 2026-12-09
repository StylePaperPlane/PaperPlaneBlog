/// <reference lib="webworker" />
import type {MediaManifest} from '../model/types';
import {decryptSegment} from '../playback/segmentCrypto';
import type {SecureMediaWorkerMessage, SegmentKeyRequest, SegmentKeyResponse} from './protocol';
import {parsePlaintextRange} from './range';
import {boundedFetch} from '../playback/verifiedFetch';
declare const self: ServiceWorkerGlobalScope;
interface RegisteredLease {owner: string; manifest: MediaManifest; baseUrl: string; deadline: number; timer?: ReturnType<typeof setTimeout>; keys: Map<number, CryptoKey>; streams: Set<AbortController>}
const leases = new Map<string, RegisteredLease>();
self.addEventListener('install', event => event.waitUntil(self.skipWaiting()));
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));
self.addEventListener('message', event => {
    const message = event.data as SecureMediaWorkerMessage;
    if (!message || typeof message.type !== 'string') return;
    if (message.type === 'claim-media-clients') {event.waitUntil(self.clients.claim()); return;}
    const owner = event.source && 'id' in event.source ? event.source.id : undefined;
    if (!owner) return;
    expireLeases();
    if (message.type === 'register-media-lease') {
        // A page owns one bounded stream registry; takeover cannot reuse old keys.
        for (const [id, item] of leases) if (item.owner === owner) dispose(id);
        const valid = message.manifest.protocol === 'PPM2' && message.validForMs > 0 && message.manifest.segments.length > 0 && message.manifest.segments.length <= 8_000 && leases.size < 64;
        if (valid) {
            leases.set(message.leaseId, {owner, manifest: message.manifest, baseUrl: message.baseUrl, deadline: performance.now() + Math.min(30_000, message.validForMs), keys: new Map(), streams: new Set()});
            scheduleExpiry(message.leaseId);
        }
        event.ports[0]?.postMessage({ok: valid, error: valid ? undefined : 'PPM2 注册无效'});
    } else {
        const registered = leases.get(message.leaseId);
        if (registered?.owner !== owner) return;
        if (message.type === 'release-media-lease') dispose(message.leaseId);
        if (message.type === 'renew-media-lease') {registered.deadline = performance.now() + Math.max(0, Math.min(30_000, message.validForMs)); scheduleExpiry(message.leaseId);}
    }
});
self.addEventListener('fetch', event => {
    const url = new URL(event.request.url);
    if (url.origin !== self.location.origin || !url.pathname.startsWith('/__media/')) return;
    event.respondWith(serve(event, url));
});
function dispose(id: string) {const item = leases.get(id); clearTimeout(item?.timer); item?.keys.clear(); for (const abort of item?.streams ?? []) abort.abort(); leases.delete(id);}
function scheduleExpiry(id: string) {const item=leases.get(id);if(!item) return;clearTimeout(item.timer);item.timer=setTimeout(()=>{if(performance.now()>=item.deadline) dispose(id);else scheduleExpiry(id);},Math.max(0,item.deadline-performance.now()));}
function expireLeases() {for (const [id, lease] of leases) if (performance.now() >= lease.deadline) dispose(id);}
async function serve(event: FetchEvent, url: URL): Promise<Response> {
    expireLeases();
    const match=/^\/__media\/([0-9a-f-]{36})\/(\d+)\.mp4$/.exec(url.pathname);
    const lease=match?leases.get(match[1]):undefined;
    const segment=match?lease?.manifest.segments[Number(match[2])]:undefined;
    if(!match || !lease || !segment || lease.owner!==event.clientId || lease.manifest.container!=='fmp4') return new Response(null,{status:410,headers:{'Cache-Control':'no-store'}});
    const request=event.request;
    if(request.method!=='GET' && request.method!=='HEAD') return new Response(null,{status:405});
    let range: ReturnType<typeof parsePlaintextRange>;
    try {range=parsePlaintextRange(request.headers.get('range'),segment.byteLength);}catch{return new Response(null,{status:416});}
    const headers=new Headers({'Content-Type':'audio/mp4','Cache-Control':'no-store','Content-Length':String(range.end-range.start+1),'Accept-Ranges':'bytes'});
    if(range.partial) headers.set('Content-Range','bytes '+range.start+'-'+range.end+'/'+segment.byteLength);
    if(request.method==='HEAD') return new Response(null,{status:range.partial?206:200,headers});
    if(lease.streams.size>=2) lease.streams.values().next().value?.abort();
    const abort=new AbortController();lease.streams.add(abort);
    const cancel=()=>abort.abort();request.signal.addEventListener('abort',cancel,{once:true});
    try {
        let key=lease.keys.get(segment.index);
        if(!key) {key=await requestKey(lease,match[1],segment.index,abort.signal);lease.keys.set(segment.index,key);}
        while(lease.keys.size>4) lease.keys.delete(lease.keys.keys().next().value??-1);
        const cipherUrl=new URL(segment.cipherPath,lease.baseUrl.replace(/\/$/,'')+'/');
        if(cipherUrl.origin!==new URL(lease.baseUrl).origin || !/^\/assets\/[a-f0-9]{64}\.pp2$/.test(cipherUrl.pathname)) throw new Error('密文地址无效');
        if(segment.byteLength>8*1024*1024) throw new Error('分段读取失败');
        const encrypted=await boundedFetch(cipherUrl.href,segment.byteLength+16,abort.signal);
        if(encrypted.byteLength!==segment.byteLength+16) throw new Error('分段长度无效');
        const plaintext=await decryptSegment(lease.manifest,segment,key,encrypted);
        if(abort.signal.aborted || performance.now()>=lease.deadline) throw new Error('播放已撤销');
        return new Response(plaintext.slice(range.start,range.end+1),{status:range.partial?206:200,headers});
    }catch{return new Response(null,{status:503,headers:{'Cache-Control':'no-store'}});}
    finally{abort.abort();lease.streams.delete(abort);request.signal.removeEventListener('abort',cancel);}
}

async function requestKey(lease: RegisteredLease, leaseId: string, index: number, signal: AbortSignal): Promise<CryptoKey> {
    const client = await self.clients.get(lease.owner);
    if (!client) throw new Error('所属页面已关闭');
    return new Promise((resolve, reject) => {
        const channel = new MessageChannel();
        const finish = (key?: CryptoKey, error?: unknown) => {clearTimeout(timer); signal.removeEventListener('abort', cancel); if (!key) channel.port1.postMessage({cancel: true}); channel.port1.close(); if (key) resolve(key); else reject(error);};
        const cancel = () => finish(undefined, new DOMException('播放已取消', 'AbortError'));
        const timer = setTimeout(() => finish(undefined, new Error('分段授权超时')), 20_000);
        signal.addEventListener('abort', cancel, {once: true});
        channel.port1.onmessage = (event: MessageEvent<SegmentKeyResponse>) => event.data.ok ? finish(event.data.key) : finish(undefined, new Error(event.data.error));
        if (signal.aborted) cancel(); else client.postMessage({type: 'media-segment-key', leaseId, index} satisfies SegmentKeyRequest, [channel.port2]);
    });
}
export {};
