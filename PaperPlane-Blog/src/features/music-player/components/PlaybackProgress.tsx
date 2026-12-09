import {useRef, useState} from 'react';
import {formatTime} from '../lib/lyricParser';

interface Props {
    currentTime: number;
    duration: number;
    onSeek: (percentage: number) => void | Promise<void>;
}

export default function PlaybackProgress({currentTime, duration, onSeek}: Props) {
    const [preview, setPreview] = useState<number | null>(null);
    const pointer = useRef<number | null>(null);
    const draft = useRef<number | null>(null);
    const version = useRef(0);

    const previewAt = (value: number) => {
        draft.current = value;
        setPreview(value);
    };

    const commit = async (value: number) => {
        const request = ++version.current;
        previewAt(value);
        try {
            await onSeek(value);
        } finally {
            if (request === version.current && pointer.current === null) {
                draft.current = null;
                setPreview(null);
            }
        }
    };

    const position = preview === null ? currentTime : duration * preview / 100;
    const cancelPointer = (id: number) => {
        if (pointer.current !== id) return;
        pointer.current = null;
        draft.current = null;
        setPreview(null);
    };
    return <div className="musicProgress">
        <span>{formatTime(position)}</span>
        <input
            type="range"
            min={0}
            max={100}
            step={0.1}
            disabled={duration <= 0}
            value={duration > 0 ? Math.max(0, Math.min(100, preview ?? currentTime / duration * 100)) : 0}
            onPointerDown={event => {
                if (event.button !== 0 || pointer.current !== null) return;
                pointer.current = event.pointerId;
                version.current++;
                draft.current = null;
                event.currentTarget.setPointerCapture?.(event.pointerId);
            }}
            onChange={event => {
                const value = event.currentTarget.valueAsNumber;
                if (pointer.current !== null) previewAt(value);
                else void commit(value);
            }}
            onPointerUp={event => {
                if (pointer.current !== event.pointerId) return;
                pointer.current = null;
                if (draft.current !== null) void commit(draft.current);
                else setPreview(null);
            }}
            onPointerCancel={event => cancelPointer(event.pointerId)}
            onLostPointerCapture={event => cancelPointer(event.pointerId)}
            aria-label="播放进度"
            aria-valuetext={`${formatTime(position)} / ${formatTime(duration)}`}
        />
        <span>{formatTime(duration)}</span>
    </div>;
}
