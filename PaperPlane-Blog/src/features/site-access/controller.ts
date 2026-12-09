import type {ProtectionResponse} from '../blog-api/types';
export type AccessFailure = Omit<ProtectionResponse, 'code'>;
export interface AccessState extends AccessFailure {
    kind: 'challenge' | 'cooldown' | 'unavailable';
    retryAt: number;
}
let state: AccessState | null = null;
const listeners = new Set<() => void>();
let pending: {promise: Promise<void>; resolve: () => void; reject: (error: Error) => void; timer: ReturnType<typeof setTimeout>} | null = null;
function publish(value: AccessState | null) {state = value; listeners.forEach(listener => listener());}
export const getAccessState = () => state;
export function subscribeAccess(listener: () => void) {listeners.add(listener); return () => {listeners.delete(listener);};}
export function accessFailure(value: unknown): AccessFailure | null {
    if (!value || typeof value !== 'object') return null;
    const input = value as Record<string, unknown>;
    if (typeof input.reason !== 'string' || !/^(reader_|article_|bulk_|verification_|cross_site_)/.test(input.reason)) return null;
    return {reason: input.reason, retryAfter: typeof input.retryAfter === 'number' ? Math.min(3600, Math.max(0, input.retryAfter)) : 0, verificationRequired: input.verificationRequired === true};
}
export function showAccessFailure(failure: AccessFailure, status: number) {
    if (pending) return;
    publish({...failure, kind: status === 503 ? 'unavailable' : 'cooldown', retryAt: Date.now() + failure.retryAfter * 1000});
}
// All simultaneous rejected reads share one challenge and resume only after the
// server accepts it. The budget remains entirely on the server.
export function requestAccessVerification(failure: AccessFailure): Promise<void> {
    if (pending) return pending.promise;
    let resolve!: () => void;
    let reject!: (error: Error) => void;
    const promise = new Promise<void>((yes, no) => {resolve = yes; reject = no;});
    const timer = setTimeout(() => cancelAccessVerification(), 300_000);
    pending = {promise, resolve, reject, timer};
    publish({...failure, kind: 'challenge', retryAt: 0});
    return promise;
}
export function completeAccessVerification() {
    const current = pending; pending = null;
    if (current) {clearTimeout(current.timer); current.resolve();}
    publish(null);
}
export function cancelAccessVerification() {
    const current = pending; pending = null;
    if (current) {clearTimeout(current.timer); current.reject(new Error('阅读验证已取消，请重试读取'));}
    publish(null);
}
