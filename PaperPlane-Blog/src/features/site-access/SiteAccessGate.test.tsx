import {act, cleanup, render, screen, waitFor} from '@testing-library/react';
import {afterEach, beforeEach, expect, it, vi} from 'vitest';
import {SiteAccessGate} from './SiteAccessGate';
import {cancelAccessVerification, getAccessState, requestAccessVerification} from './controller';
import type {TurnstileOptions} from '../login-security/model/turnstile';

const computedStyle = window.getComputedStyle.bind(window);
beforeEach(() => {vi.spyOn(window, 'getComputedStyle').mockImplementation(element => computedStyle(element));});
afterEach(() => {cleanup(); cancelAccessVerification(); vi.unstubAllGlobals(); vi.unstubAllEnvs(); vi.restoreAllMocks(); delete window.turnstile;});
it('binds a server challenge to site_access and waits for server verification before resuming', async () => {
    vi.stubEnv('VITE_LOGIN_TURNSTILE_SITE_KEY', 'site-key');
    let options: TurnstileOptions | undefined;
    const remove = vi.fn();
    window.turnstile = {render: vi.fn((_node, input) => {options = input; return 'widget';}), remove};
    const fetcher = vi.fn().mockResolvedValueOnce({ok: true, json: async () => ({data: {challengeId: 'bound-cdata', expiresAt: 123}})})
        .mockResolvedValueOnce({ok: true, json: async () => ({data: {verified: true}})});
    vi.stubGlobal('fetch', fetcher);
    const pending = requestAccessVerification({reason: 'bulk_reading_detected', verificationRequired: true, retryAfter: 0});
    render(<SiteAccessGate />);
    await waitFor(() => expect(options?.cData).toBe('bound-cdata'));
    expect(options?.action).toBe('site_access');
    await act(async () => {options?.callback('single-use-token'); await pending;});
    expect(fetcher.mock.calls[1][0]).toContain('/api/v2/site-access/verify');
    expect(JSON.parse(fetcher.mock.calls[1][1].body)).toEqual({challengeId: 'bound-cdata', token: 'single-use-token'});
    expect(getAccessState()).toBeNull();
    expect(remove).toHaveBeenCalledWith('widget');
});
it('does not release pending reads when verification infrastructure fails', async () => {
    vi.stubEnv('VITE_LOGIN_TURNSTILE_SITE_KEY', 'site-key');
    window.turnstile = {render: vi.fn(() => 'widget'), remove: vi.fn()};
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ok: false, status: 503, json: async () => ({})}));
    const pending = requestAccessVerification({reason: 'bulk_reading_detected', verificationRequired: true, retryAfter: 0});
    const rejected = expect(pending).rejects.toThrow('验证已取消');
    render(<SiteAccessGate />);
    expect(await screen.findByText('验证服务暂时不可用，请稍后重试')).toBeInTheDocument();
    expect(getAccessState()?.kind).toBe('challenge');
    act(() => cancelAccessVerification());
    await rejected;
});
