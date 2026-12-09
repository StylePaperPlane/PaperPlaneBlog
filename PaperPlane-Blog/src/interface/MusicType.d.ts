export interface MusicTrack {
    musicKey: number;
    assetId?: string;
    title: string;
    artist?: string;
    audioFormat: 'mp3' | 'flac';
    coverUrl: string;
    lyricUrl: string;
    sortOrder: number;
    enabled: boolean;
    createTime?: string;
    updateTime?: string;
    manifestUrl?: string;
    manifestSha256?: string;
}
