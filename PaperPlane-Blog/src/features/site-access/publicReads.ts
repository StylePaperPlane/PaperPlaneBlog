import {CanceledError, type AxiosAdapter, type AxiosRequestConfig} from 'axios';

const MAX_PARALLEL_READS = 4;

export function isPublicRead({method, url = ''}: AxiosRequestConfig) {
    return (method === 'get' && url.startsWith('/api/v2/') && !url.startsWith('/api/v2/admin/')) ||
        (method === 'post' && url === '/api/v2/notes/search');
}

// Run the transport inside the queue. Response handling, including any wait for
// an access challenge, happens after the transport slot has already been freed.
export function limitPublicReads(transport: AxiosAdapter): AxiosAdapter {
    let active = 0;
    const queue: Array<() => void> = [];
    return config => {
        if (!isPublicRead(config)) return transport(config);
        return new Promise((resolve, reject) => {
            const signal = config.signal;
            if (signal?.aborted) {
                reject(new CanceledError());
                return;
            }
            function cancel() {
                const index = queue.indexOf(start);
                if (index >= 0) queue.splice(index, 1);
                reject(new CanceledError());
            }
            function start() {
                signal?.removeEventListener?.('abort', cancel);
                active++;
                void Promise.resolve().then(() => transport(config)).then(resolve, reject).finally(() => {
                    active--;
                    queue.shift()?.();
                });
            }
            if (active < MAX_PARALLEL_READS) start();
            else {
                queue.push(start);
                signal?.addEventListener?.('abort', cancel, {once: true});
            }
        });
    };
}

export function waitForReadSlot(seconds: number, signal: AxiosRequestConfig['signal']) {
    return new Promise<void>((resolve, reject) => {
        if (signal?.aborted) {
            reject(new CanceledError());
            return;
        }
        const timer = setTimeout(() => {
            signal?.removeEventListener?.('abort', cancel);
            resolve();
        }, seconds * 1000);
        function cancel() {
            clearTimeout(timer);
            reject(new CanceledError());
        }
        signal?.addEventListener?.('abort', cancel, {once: true});
    });
}
