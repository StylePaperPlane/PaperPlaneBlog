import type {MediaManifest, MediaSegment} from '../model/types';
export function decodeBase64Url(value: string): ArrayBuffer {
    return Uint8Array.from(atob(value.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0)).buffer;
}
export function segmentAad(manifest: MediaManifest, segment: MediaSegment): ArrayBuffer {
    const bytes = new Uint8Array(72);
    bytes.set(new TextEncoder().encode('PPM2'));
    for (const [offset, id] of [[4, manifest.assetId], [20, manifest.assetVersion]] as const) {
        bytes.set(Uint8Array.from(id.replace(/-/g, '').match(/../g) ?? [], pair => parseInt(pair, 16)), offset);
    }
    const view = new DataView(bytes.buffer); view.setUint32(36, segment.index, false);
    [segment.byteOffset, segment.byteLength, segment.startMs, segment.endMs].forEach((v, i) => view.setBigUint64(40 + i * 8, BigInt(v), false));
    return bytes.buffer;
}
export async function decryptSegment(manifest: MediaManifest, segment: MediaSegment, key: CryptoKey, ciphertext: ArrayBuffer): Promise<Uint8Array> {
    const digest = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', ciphertext)), b => b.toString(16).padStart(2, '0')).join('');
    if (digest !== segment.sha256) throw new Error('媒体密文校验失败');
    return new Uint8Array(await crypto.subtle.decrypt({name: 'AES-GCM', iv: decodeBase64Url(segment.nonce), additionalData: segmentAad(manifest, segment)}, key, ciphertext));
}
