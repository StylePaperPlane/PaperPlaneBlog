import {RefObject, useCallback, useEffect, useMemo, useRef, useState} from "react";
import type {MusicTrack} from "../../../interface/MusicType";
import {prepareTrackPlayback} from "../../secure-media/playback/preparePlayback";
import {recordMusicPlay} from "../../analytics/record";
import {describeMediaError, describePlayError, describeSourceError} from "../lib/mediaError";
import {AudioSourceError, type AudioController, type AudioSourceResolver, type PlayerNotice, type PreparedAudioSource} from "../model/types";

interface UseAudioControllerOptions {
    playlist: MusicTrack[];
    volume: number;
    playerRootRef: RefObject<HTMLElement>;
    prepareSource?: AudioSourceResolver;
}

export const useAudioController = ({playlist, volume, playerRootRef, prepareSource}: UseAudioControllerOptions): AudioController => {
    const [sourceAttempt, setSourceAttempt] = useState(0);
    const audioRef = useRef<HTMLAudioElement | null>(null);
    const playlistRef = useRef(playlist);
    const currentTrackKeyRef = useRef<number | null>(playlist[0]?.musicKey ?? null);
    const playIntentRef = useRef(false);
    const failedTrackKeysRef = useRef<Set<number>>(new Set());
    const nextRef = useRef<() => void>(() => undefined);
    const trackFailureRef = useRef<(error: unknown) => void>(() => undefined);
    const sourceReadyRef = useRef(false);
    const activeSourceRef = useRef<PreparedAudioSource | null>(null);
    const seekQueue = useRef(Promise.resolve());
    const latestSeek = useRef(0);
    const startSourceRef = useRef<() => void>(() => undefined);
    const [currentTrackKey, setCurrentTrackKeyState] = useState<number | null>(playlist[0]?.musicKey ?? null);
    const [playing, setPlaying] = useState(false);
    const [currentTime, setCurrentTime] = useState(0);
    const [duration, setDuration] = useState(0);
    const [notice, setNotice] = useState<PlayerNotice | null>(null);
    const [firstInteractionConsumed, setFirstInteractionConsumed] = useState(false);
    const audioHandle = useMemo(() => ({
        getElement: () => audioRef.current,
    }), []);

    const setCurrentTrackKey = useCallback((musicKey: number | null) => {
        currentTrackKeyRef.current = musicKey;
        setCurrentTrackKeyState(musicKey);
    }, []);

    const currentIndex = playlist.findIndex(track => track.musicKey === currentTrackKey);
    const currentTrack = currentIndex >= 0 ? playlist[currentIndex] : undefined;

    const moveToNextPlayable = useCallback(() => {
        const tracks = playlistRef.current;
        if (!tracks.length) return;
        const failed = failedTrackKeysRef.current;
        const currentIndex = Math.max(0, tracks.findIndex(track => track.musicKey === currentTrackKeyRef.current));

        for (let offset = 1; offset <= tracks.length; offset += 1) {
            const candidateIndex = (currentIndex + offset) % tracks.length;
            if (!failed.has(tracks[candidateIndex].musicKey)) {
                setCurrentTrackKey(tracks[candidateIndex].musicKey);
                return;
            }
        }

        playIntentRef.current = false;
        audioRef.current?.pause();
        setNotice({kind: 'error', text: '所有歌曲暂时都无法播放'});
    }, [setCurrentTrackKey]);

    const handleTrackFailure = useCallback((error: unknown) => {
        const tracks = playlistRef.current;
        const track = tracks.find(item => item.musicKey === currentTrackKeyRef.current);
        if (!track || failedTrackKeysRef.current.has(track.musicKey)) return;

        const {message, skippable} = describeSourceError(error);
        if (!skippable) {
            playIntentRef.current = false;
            audioRef.current?.pause();
            activeSourceRef.current?.release();
            activeSourceRef.current = null;
            sourceReadyRef.current = false;
            startSourceRef.current = () => setSourceAttempt(value => value + 1);
            setNotice({kind: 'error', text: message});
            return;
        }

        failedTrackKeysRef.current.add(track.musicKey);
        if (!playIntentRef.current) {
            setNotice({kind: 'error', text: message});
            return;
        }
        if (failedTrackKeysRef.current.size >= tracks.length) {
            playIntentRef.current = false;
            audioRef.current?.pause();
            setNotice({kind: 'error', text: '所有歌曲暂时都无法播放'});
            return;
        }

        setNotice({kind: 'info', text: `${track.title} 无法播放，正在尝试下一首`});
        moveToNextPlayable();
    }, [moveToNextPlayable]);

    trackFailureRef.current = handleTrackFailure;

    const requestPlay = useCallback((resetFailures = false) => {
        const audio = audioRef.current;
        const track = playlistRef.current.find(item => item.musicKey === currentTrackKeyRef.current);
        if (!audio || !track) return;

        if (resetFailures) failedTrackKeysRef.current.clear();
        playIntentRef.current = true;
        if (!sourceReadyRef.current) {
            startSourceRef.current();
            return;
        }
        audio.play()
            .then(() => setNotice(null))
            .catch(error => {
                const details = describePlayError(error);
                if (!details.message) return;
                if (details.blocked) {
                    setNotice({kind: 'info', text: details.message});
                    return;
                }
                if (details.skippable) {
                    trackFailureRef.current(details.message);
                    return;
                }
                setNotice({kind: 'error', text: details.message});
            });
    }, []);

    const selectRelativeTrack = useCallback((direction: 1 | -1) => {
        const tracks = playlistRef.current;
        if (!tracks.length) return;
        failedTrackKeysRef.current.clear();
        setNotice(null);
        const currentIndex = Math.max(0, tracks.findIndex(track => track.musicKey === currentTrackKeyRef.current));
        const nextIndex = (currentIndex + direction + tracks.length) % tracks.length;
        setCurrentTrackKey(tracks[nextIndex].musicKey);
    }, [setCurrentTrackKey]);

    const next = useCallback(() => selectRelativeTrack(1), [selectRelativeTrack]);
    const previous = useCallback(() => selectRelativeTrack(-1), [selectRelativeTrack]);
    nextRef.current = next;

    useEffect(() => {
        const audio = new Audio();
        let recordedLease: string | undefined;
        audio.preload = 'metadata';
        audioRef.current = audio;

        const handleTimeUpdate = () => setCurrentTime(audio.currentTime);
        const handleDuration = () => setDuration(Number.isFinite(audio.duration) ? audio.duration : 0);
        const handleEnded = () => {
            if (playIntentRef.current) nextRef.current();
        };
        const handlePlay = () => setPlaying(true);
        const handlePlaying = () => {
            const lease = activeSourceRef.current?.leaseId;
            if (!lease || lease === recordedLease || !sourceReadyRef.current) return;
            recordedLease = lease;
            recordMusicPlay(lease);
        };
        const handlePause = () => setPlaying(false);
        const handleError = () => trackFailureRef.current(new AudioSourceError(describeMediaError(audio.error), true));

        audio.addEventListener('timeupdate', handleTimeUpdate);
        audio.addEventListener('loadedmetadata', handleDuration);
        audio.addEventListener('durationchange', handleDuration);
        audio.addEventListener('ended', handleEnded);
        audio.addEventListener('play', handlePlay);
        audio.addEventListener('playing', handlePlaying);
        audio.addEventListener('pause', handlePause);
        audio.addEventListener('error', handleError);

        return () => {
            playIntentRef.current = false;
            sourceReadyRef.current = false;
            activeSourceRef.current?.release();
            activeSourceRef.current = null;
            audio.pause();
            audio.removeAttribute('src');
            audio.load();
            audio.removeEventListener('timeupdate', handleTimeUpdate);
            audio.removeEventListener('loadedmetadata', handleDuration);
            audio.removeEventListener('durationchange', handleDuration);
            audio.removeEventListener('ended', handleEnded);
            audio.removeEventListener('play', handlePlay);
            audio.removeEventListener('playing', handlePlaying);
            audio.removeEventListener('pause', handlePause);
            audio.removeEventListener('error', handleError);
            audioRef.current = null;
        };
    }, []);

    useEffect(() => {
        playlistRef.current = playlist;
        if (!playlist.length) {
            playIntentRef.current = false;
            audioRef.current?.pause();
            setCurrentTrackKey(null);
            return;
        }
        if (!playlist.some(track => track.musicKey === currentTrackKeyRef.current)) {
            failedTrackKeysRef.current.clear();
            setCurrentTrackKey(playlist[0].musicKey);
        }
    }, [playlist, setCurrentTrackKey]);

    useEffect(() => {
        if (audioRef.current) audioRef.current.volume = Math.min(1, Math.max(0, volume));
    }, [volume]);

    useEffect(() => {
        const audio = audioRef.current;
        if (!audio || !currentTrack) return;
        const abortController = new AbortController();
        let preparedSource: PreparedAudioSource | null = null;
        let sourceStarted = false;
        sourceReadyRef.current = false;
        audio.pause();
        audio.removeAttribute('src');
        audio.load();
        setCurrentTime(0);
        setDuration(0);
        setNotice(null);

        const resolveSource: AudioSourceResolver = prepareSource
            ?? prepareTrackPlayback;
        const startSource = () => {
            if (sourceStarted || abortController.signal.aborted) return;
            sourceStarted = true;
            void resolveSource(currentTrack, abortController.signal)
                .then(source => {
                    preparedSource = source;
                    if (abortController.signal.aborted) {
                        source.release();
                        return;
                    }
                    activeSourceRef.current?.release();
                    activeSourceRef.current = source;
                    source.attach?.(audio);
                    audio.src = source.url;
                    audio.load();
                    const markReady = () => {
                        if (abortController.signal.aborted || activeSourceRef.current !== source) return;
                        sourceReadyRef.current = true;
                        setNotice(null);
                        if (playIntentRef.current) requestPlay();
                    };
                    const reportSourceFailure = (error: unknown) => {
                        if (abortController.signal.aborted || (error instanceof DOMException && error.name === 'AbortError')) return;
                        trackFailureRef.current(error);
                    };
                    if (source.ready) {
                        void source.ready.then(markReady).catch(reportSourceFailure);
                    } else {
                        markReady();
                    }
                    void source.completed?.catch(error => {
                        if (!sourceReadyRef.current) return;
                        reportSourceFailure(error);
                    });
                })
                .catch(error => {
                    if (abortController.signal.aborted || (error instanceof DOMException && error.name === 'AbortError')) return;
                    trackFailureRef.current(error);
                });
        };
        startSourceRef.current = startSource;
        if (playIntentRef.current) startSource();

        return () => {
            abortController.abort();
            if (startSourceRef.current === startSource) startSourceRef.current = () => undefined;
            sourceReadyRef.current = false;
            if (preparedSource && activeSourceRef.current === preparedSource) {
                preparedSource.release();
                activeSourceRef.current = null;
            }
        };
    }, [currentTrack, prepareSource, requestPlay, sourceAttempt]);

    useEffect(() => {
        if (firstInteractionConsumed || !playlist.length) return;
        const handleFirstPointerDown = (event: PointerEvent) => {
            const target = event.target;
            if (target instanceof Node && playerRootRef.current?.contains(target)) return;
            setFirstInteractionConsumed(true);
            requestPlay(true);
        };
        document.addEventListener('pointerdown', handleFirstPointerDown);
        return () => document.removeEventListener('pointerdown', handleFirstPointerDown);
    }, [firstInteractionConsumed, playerRootRef, playlist.length, requestPlay]);

    const togglePlay = useCallback(() => {
        const audio = audioRef.current;
        if (!audio || !playlistRef.current.some(track => track.musicKey === currentTrackKeyRef.current)) return;
        setFirstInteractionConsumed(true);

        if (audio.paused) {
            requestPlay(true);
        } else {
            playIntentRef.current = false;
            audio.pause();
            setNotice(null);
        }
    }, [requestPlay]);

    const selectTrack = useCallback((musicKey: number) => {
        if (!playlistRef.current.some(track => track.musicKey === musicKey)) return;
        setFirstInteractionConsumed(true);
        failedTrackKeysRef.current.clear();
        setNotice(null);
        if (musicKey !== currentTrackKeyRef.current) setCurrentTrackKey(musicKey);
    }, [setCurrentTrackKey]);

    const seek = useCallback((percentage: number) => {
        const audio = audioRef.current;
        if (!audio || !Number.isFinite(audio.duration) || audio.duration <= 0) return;
        const target = Math.min(audio.duration - 0.01, Math.max(0, percentage / 100 * audio.duration));
        const source = activeSourceRef.current;
        const seekSource = source?.seek;
        if (seekSource) {
            const request = ++latestSeek.current;
            const operation = seekQueue.current.then(async () => {
                if (request !== latestSeek.current || activeSourceRef.current !== source) return;
                try {
                    const position = await seekSource(target);
                    if (activeSourceRef.current === source) {
                        audio.currentTime = position;
                        setCurrentTime(position);
                    }
                } catch (error) {
                    if (activeSourceRef.current === source) trackFailureRef.current(error);
                }
            });
            seekQueue.current = operation;
            return operation;
        }
        audio.currentTime = target;
        setCurrentTime(target);
    }, []);

    return {
        audio: audioHandle,
        currentTrack,
        currentIndex: Math.max(0, currentIndex),
        playing,
        currentTime,
        duration,
        notice,
        togglePlay,
        next,
        previous,
        selectTrack,
        seek,
    };
};
