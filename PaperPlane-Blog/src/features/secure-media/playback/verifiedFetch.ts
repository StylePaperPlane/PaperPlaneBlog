export async function boundedFetch(url: string, limit: number, signal: AbortSignal): Promise<ArrayBuffer> {
    const controller = new AbortController();
    const cancel = () => controller.abort(signal.reason);
    signal.addEventListener('abort', cancel, {once: true}); if (signal.aborted) cancel();
    const timer = setTimeout(() => controller.abort(new Error('媒体元数据读取超时')), 8_000);
    try {return await readBounded(url, limit, controller.signal);}
    finally {clearTimeout(timer); signal.removeEventListener('abort', cancel);}
}
async function readBounded(url: string, limit: number, signal: AbortSignal): Promise<ArrayBuffer> {
    const response = await fetch(url, {signal, credentials: 'omit'});
    if (!response.ok || !response.body || Number(response.headers.get('content-length')) > limit) throw new Error('媒体元数据读取失败');
    const reader = response.body.getReader(); const chunks: Uint8Array[] = []; let size = 0;
    try {
        for (;;) {
            const {value, done} = await reader.read(); if (done) break;
            size += value.byteLength; if (size > limit) throw new Error('媒体元数据超过限制'); chunks.push(value);
        }
    } finally {await reader.cancel().catch(() => undefined); reader.releaseLock();}
    const bytes = new Uint8Array(size); let offset = 0;
    for (const chunk of chunks) {bytes.set(chunk, offset); offset += chunk.length;}
    return bytes.buffer;
}
export async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
    return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)), byte => byte.toString(16).padStart(2, '0')).join('');
}
