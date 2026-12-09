import type {MediaManifest} from '../model/types';
export type SecureMediaWorkerMessage =
    | {type: 'claim-media-clients'}
    | {type: 'register-media-lease'; leaseId: string; manifest: MediaManifest; baseUrl: string; validForMs: number}
    | {type: 'renew-media-lease'; leaseId: string; validForMs: number}
    | {type: 'release-media-lease'; leaseId: string};
export interface WorkerAcknowledgement {ok: boolean; error?: string}
export interface SegmentKeyRequest {type: 'media-segment-key'; leaseId: string; index: number}
export type SegmentKeyResponse = {ok: true; key: CryptoKey} | {ok: false; error: string};
