/** Bound transport time without counting time spent completing a challenge. */
export async function timed<T>(signal: AbortSignal, operation: (signal: AbortSignal) => Promise<T>): Promise<T> {
    const controller = new AbortController();
    const abort = () => controller.abort(signal.reason);
    signal.addEventListener('abort', abort, {once: true}); if (signal.aborted) abort();
    const timer = setTimeout(() => controller.abort(new Error('播放请求超时')), 6_000);
    try {return await operation(controller.signal);}
    finally {clearTimeout(timer); signal.removeEventListener('abort', abort);}
}
