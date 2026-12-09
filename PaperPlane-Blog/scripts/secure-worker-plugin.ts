import {build} from 'esbuild';
import type {Plugin} from 'vite';
import {resolve} from 'node:path';
/** Development serves the same self-contained classic worker as production. */
export function secureWorkerPlugin(): Plugin {
    let pending: Promise<string> | undefined;
    return {
        name: 'paperplane-secure-worker',
        configureServer(server) {
            server.middlewares.use('/__media/', (_request, response) => {response.statusCode = 410; response.setHeader('Cache-Control','no-store'); response.end();});
            server.middlewares.use('/__secure-media-worker.js', (_request, response, next) => {
                pending ??= build({entryPoints: [resolve('src/features/secure-media/worker/secureMediaWorker.ts')], bundle: true, format: 'iife', target: 'es2022', write: false}).then(output => output.outputFiles[0].text).catch(error => {pending = undefined; throw error;});
                void pending.then(script => {response.setHeader('Content-Type', 'application/javascript'); response.setHeader('Cache-Control', 'no-store'); response.setHeader('Service-Worker-Allowed', '/'); response.end(script);}).catch(next);
            });
        },
        handleHotUpdate() {pending = undefined;},
    };
}
