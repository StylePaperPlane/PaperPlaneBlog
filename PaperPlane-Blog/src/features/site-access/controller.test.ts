import {afterEach, describe, expect, it, vi} from 'vitest';
import {accessFailure, cancelAccessVerification, completeAccessVerification, getAccessState, requestAccessVerification} from './controller';

const failure = {reason: 'bulk_reading_detected', retryAfter: 0, verificationRequired: true};
afterEach(() => {cancelAccessVerification(); vi.useRealTimers();});
describe('reading verification coordination', () => {
    it('shares one verification for simultaneous reads and resumes all after success', async () => {
        const first = requestAccessVerification(failure);
        const second = requestAccessVerification(failure);
        expect(first).toBe(second);
        expect(getAccessState()?.kind).toBe('challenge');
        completeAccessVerification();
        await expect(first).resolves.toBeUndefined();
        await expect(second).resolves.toBeUndefined();
        expect(getAccessState()).toBeNull();
    });
    it('rejects cancelled/expired reads rather than letting them remain pending', async () => {
        vi.useFakeTimers();
        const pending = requestAccessVerification(failure);
        const rejected = expect(pending).rejects.toThrow('验证已取消');
        vi.advanceTimersByTime(300_000);
        await rejected;
        expect(getAccessState()).toBeNull();
    });
    it('accepts only structured site protection failures', () => {
        expect(accessFailure({message: 'denied'})).toBeNull();
        expect(accessFailure({reason: 'music_device_blocked'})).toBeNull();
        expect(accessFailure({reason: 'reader_edge_rate_limited', retryAfter: 5})).toMatchObject({retryAfter: 5, verificationRequired: false});
    });
});
