import {mediaClient} from '../api/client';
import {getDeviceIdentity} from '../identity/deviceIdentity';
import {accessError, withPlaybackChallenge} from '../api/playback';
import {timed} from '../api/request';
let pending: Promise<void> | undefined;
let expiresAt = 0;
export function invalidatePlaybackSession() {expiresAt = 0;}
export async function ensurePlaybackSession(signal: AbortSignal): Promise<void> {
    if (Date.now() < expiresAt - 60_000) return;
    pending ??= create(signal).finally(() => {pending = undefined;});
    return pending;
}
async function create(signal: AbortSignal) {
    const identity = await getDeviceIdentity();
    const result = await timed(signal, requestSignal => mediaClient.POST('/v2/playback/sessions', {signal: requestSignal, body: {
        fingerprintSha256: identity.fingerprintSha256, fingerprintVersion: 1,
        devicePublicKey: {kty: 'RSA', alg: 'RSA-OAEP-256', n: identity.publicJwk.n ?? '', e: identity.publicJwk.e ?? ''},
    }}));
    if (!result.data) throw accessError(result.response.status, result.error);
    const session = result.data.data;
    await withPlaybackChallenge(async () => {
        if (session.decision.action !== 'allow') {
            const error = accessError(403, {decision: session.decision});
            session.decision = {...session.decision, action: 'allow'};
            throw error;
        }
    }, signal);
    expiresAt = session.expiresAt;
}
