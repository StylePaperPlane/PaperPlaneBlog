import type {components} from '../api/schema';
import type {MusicTrack} from '../../../interface/MusicType';
export type MediaManifest = components['schemas']['MediaManifest'];
export type MediaSegment = components['schemas']['MediaSegment'];
export type PlaybackLease = components['schemas']['PlaybackLease'];
export type SegmentKeyGrant = components['schemas']['SegmentKeyGrant'];
export type RiskDecision = components['schemas']['RiskDecision'];
export type SessionCreated = components['schemas']['SessionCreated'];
export interface DeviceIdentity {privateKey: CryptoKey; publicJwk: JsonWebKey; fingerprintSha256: string; fingerprintVersion: 1}
export function assertSecureTrack(track: MusicTrack): asserts track is MusicTrack & {assetId: string; manifestUrl: string; manifestSha256: string} {
    if (!track.assetId || !track.manifestUrl || !/^[a-f0-9]{64}$/.test(track.manifestSha256 ?? '')) throw new Error('曲目缺少 PPM2 描述');
}
