import {act, cleanup, fireEvent, render, screen} from '@testing-library/react';
import {afterEach, beforeAll, describe, expect, it, vi} from 'vitest';
import type {MusicTrack} from '../../../interface/MusicType';
import type {AudioController} from '../model/types';
import PlayerPanel from './PlayerPanel';

const track: MusicTrack = {
    musicKey: 1,
    title: '测试歌曲',
    artist: '测试歌手',
    audioFormat: 'mp3',
    coverUrl: '',
    lyricUrl: '',
    sortOrder: 0,
    enabled: true,
};

const controller: AudioController = {
    audio: {getElement: () => null},
    currentTrack: track,
    currentIndex: 0,
    playing: false,
    currentTime: 0,
    duration: 180,
    notice: null,
    togglePlay: vi.fn(),
    next: vi.fn(),
    previous: vi.fn(),
    selectTrack: vi.fn(),
    seek: vi.fn(),
};

const defaultProps = {
    controller,
    lyrics: [],
    playlists: [{id: 'all' as const, name: '全部歌曲', tracks: [track]}],
    selectedPlaylistId: 'all' as const,
    playlistTracks: [track],
    volume: 0.7,
    onCollapse: vi.fn(),
    onContentModeChange: vi.fn(),
    onPlaylistChange: vi.fn(),
    onVolumeChange: vi.fn(),
};

beforeAll(() => {
    Object.defineProperty(window, 'scrollTo', {
        configurable: true,
        value: vi.fn(),
    });
});

describe('PlayerPanel content controls', () => {
    afterEach(() => {
        cleanup();
        vi.unstubAllGlobals();
    });

    it('previews multiple drag positions and seeks once on release', async () => {
        vi.stubGlobal('PointerEvent', class extends MouseEvent {
            pointerId: number;
            constructor(type: string, init: PointerEventInit) {
                super(type, init);
                this.pointerId = init.pointerId ?? 0;
            }
        });
        render(<PlayerPanel {...defaultProps} contentMode={null} />);
        const slider = screen.getByRole('slider', {name: '播放进度'});
        fireEvent.pointerDown(slider, {button: 0, pointerId: 1});
        for (const value of [10, 20, 35, 60, 75, 80]) fireEvent.change(slider, {target: {value}});
        expect(slider).toHaveValue('80');
        expect(controller.seek).not.toHaveBeenCalled();
        await act(async () => {fireEvent.pointerUp(slider, {pointerId: 1});});
        expect(controller.seek).toHaveBeenCalledTimes(1);
        expect(controller.seek).toHaveBeenCalledWith(80);
    });

    it('keeps lyrics and playlist modes mutually exclusive with Chinese labels', () => {
        const onContentModeChange = vi.fn();
        const {rerender} = render(
            <PlayerPanel {...defaultProps} contentMode={null} onContentModeChange={onContentModeChange} />,
        );

        fireEvent.click(screen.getByRole('button', {name: '显示歌词'}));
        expect(onContentModeChange).toHaveBeenLastCalledWith('lyrics');
        fireEvent.click(screen.getByRole('button', {name: '显示当前歌单'}));
        expect(onContentModeChange).toHaveBeenLastCalledWith('playlist');

        rerender(
            <PlayerPanel {...defaultProps} contentMode="lyrics" onContentModeChange={onContentModeChange} />,
        );
        const lyricsButton = screen.getByRole('button', {name: '隐藏歌词'});
        expect(lyricsButton).toHaveAttribute('aria-pressed', 'true');
        fireEvent.click(lyricsButton);
        expect(onContentModeChange).toHaveBeenLastCalledWith(null);
    });
});
