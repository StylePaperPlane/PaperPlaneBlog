import {createRoot} from 'react-dom/client';
import {PlaybackChallenge} from './PlaybackChallenge';

let pending: Promise<string> | undefined;
export function solvePlaybackChallenge(id: string, signal: AbortSignal): Promise<string> {
    if (signal.aborted) return Promise.reject(signal.reason);
    pending ??= new Promise<string>((resolve, reject) => {
        const container = document.createElement('div'); document.body.append(container);
        const root = createRoot(container);
        const finish = (token?: string) => {
            signal.removeEventListener('abort', abort);
            queueMicrotask(() => { root.unmount(); container.remove(); });
            if (token) resolve(token); else reject(new Error('安全验证已取消，请重新播放'));
        };
        const abort = () => finish();
        signal.addEventListener('abort', abort, {once: true});
        root.render(<PlaybackChallenge id={id} onDone={finish} />);
    }).finally(() => { pending = undefined; });
    return pending;
}
