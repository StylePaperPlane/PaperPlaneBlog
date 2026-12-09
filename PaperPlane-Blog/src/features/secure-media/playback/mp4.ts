/** ISO BMFF transport adaptation; encoded audio samples are never transcoded. */
export function mediaSourceTransport(format: 'mp3' | 'flac', supports: (mime: string) => boolean): {mime: string; rawMp3: boolean} {
    const candidates = format === 'flac' ? ['audio/mp4; codecs="fLaC"']
        : ['audio/mp4; codecs="mp4a.6B"', 'audio/mp4; codecs="mp3"', 'audio/mpeg'];
    const mime = candidates.find(supports);
    if (!mime) throw new Error('当前浏览器不支持此音频编码的分段播放');
    return {mime, rawMp3: mime === 'audio/mpeg'};
}
export function fragmentPayload(buffer: ArrayBuffer, rawMp3: boolean): ArrayBuffer {
    const bytes = new Uint8Array(buffer), view = new DataView(buffer);
    const parts: Uint8Array[] = [];
    let offset = 0, total = 0;
    while (offset < bytes.length) {
        if (offset + 8 > bytes.length) throw new Error('媒体分段盒头不完整');
        let size = view.getUint32(offset, false), header = 8;
        if (size === 1) {if (offset + 16 > bytes.length) throw new Error('媒体盒长度无效'); size = Number(view.getBigUint64(offset + 8, false)); header = 16;}
        if (size === 0) size = bytes.length - offset;
        if (!Number.isSafeInteger(size) || size < header || offset + size > bytes.length) throw new Error('媒体分段盒长度无效');
        const kind = String.fromCharCode(...bytes.subarray(offset + 4, offset + 8));
        if (rawMp3 ? kind === 'mdat' : kind === 'moof' || kind === 'mdat') {
            const part = bytes.subarray(offset + (rawMp3 ? header : 0), offset + size);
            parts.push(part); total += part.length;
        }
        offset += size;
    }
    if (!parts.length || total > 8 * 1024 * 1024) throw new Error('媒体分段不包含音频数据');
    const result = new Uint8Array(total); let cursor = 0;
    for (const part of parts) {result.set(part, cursor); cursor += part.length;}
    return result.buffer;
}
