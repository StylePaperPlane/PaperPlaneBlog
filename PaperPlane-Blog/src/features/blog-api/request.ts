import http from '../../apis/axios';
import type {operations} from './schema';
import {blogRoutes} from './routes';

type OperationID = keyof operations;
type Path<K extends OperationID> = operations[K]['parameters']['path'];
type Query<K extends OperationID> = operations[K]['parameters']['query'];
type Body<K extends OperationID> = operations[K] extends {requestBody: {content: infer C}}
    ? C extends {'application/json': infer B} ? B : FormData : never;
type Options<K extends OperationID> = {signal?: AbortSignal} &
    ([Path<K>] extends [never | undefined] ? {path?: never} : {path: Path<K>}) &
    ([Query<K>] extends [never | undefined] ? {query?: never} : {query?: Query<K>}) &
    ([Body<K>] extends [never] ? {body?: never} : {body: Body<K>});
type Response<K extends OperationID> = operations[K]['responses'][200] extends {content: {'application/json': infer R}} ? R : Blob;

// Route, path/query parameters, body and response all originate in Go OpenAPI.
// Keep the existing Axios instance so authentication and reader recovery stay
// centralized. Challenge verification uses its own fetch path to avoid retries.
export function blogRequest<K extends OperationID>(id: K, ...args: Record<string, never> extends Options<K> ? [options?: Options<K>] : [options: Options<K>]) {
    const route = blogRoutes[id];
    const input = args[0] as {path?: Record<string, string | number>; query?: unknown; body?: unknown; signal?: AbortSignal} | undefined;
    const url = route.path.replace(/\{([^}]+)\}/g, (_, key: string) => {
        const value = input?.path?.[key];
        if (value === undefined) throw new Error(`Missing path parameter: ${key}`);
        return encodeURIComponent(String(value));
    });
    return http<Response<K>>({url, method: route.method, params: input?.query, data: input?.body, signal: input?.signal, ...(route.binary ? {responseType: 'blob'} : {})});
}
