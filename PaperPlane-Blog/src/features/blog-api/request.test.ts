import {afterEach, expect, it} from 'vitest';
import http from '../../apis/axios';
import {blogRequest} from './request';
import {createTalk, updateTalkById} from '../../apis/TalkMethods';

const adapter = http.defaults.adapter;
afterEach(() => {http.defaults.adapter = adapter;});

it('uses generated methods, encoded paths and separate query parameters', async () => {
    const seen: {url?: string; method?: string; params?: unknown; responseType?: string}[] = [];
    http.defaults.adapter = async config => {
        seen.push({url: config.url, method: config.method, params: config.params, responseType: config.responseType});
        return {status: 200, statusText: 'OK', headers: {}, config, data: {code: 200, message: 'ok', data: []}};
    };
    await blogRequest('listImages', {query: {folderName: 'folder & name'}});
    await blogRequest('downloadImage', {path: {filename: 'space name.png'}});
    expect(seen).toEqual([
        {url: '/api/v2/admin/images', method: 'get', params: {folderName: 'folder & name'}, responseType: undefined},
        {url: '/api/v2/admin/files/space%20name.png', method: 'get', params: undefined, responseType: 'blob'},
    ]);
});

it('keeps multipart data intact and sends talk commands without audit fields', async () => {
    const bodies: unknown[] = [];
    http.defaults.adapter = async config => {
        bodies.push(config.data instanceof FormData ? config.data : JSON.parse(config.data));
        return {status: 200, statusText: 'OK', headers: {}, config, data: {code: 200, message: 'ok', data: null}};
    };
    const body = new FormData();
    body.append('file', new File(['image'], 'image.png', {type: 'image/png'}));
    await blogRequest('uploadImage', {body});
    await createTalk({talkTitle: 'title', content: 'body'});
    await updateTalkById({talkTitle: 'updated', content: 'body'}, 7);
    expect(bodies[0]).toBe(body);
    expect(bodies.slice(1)).toEqual([{talkTitle: 'title', content: 'body'}, {talkTitle: 'updated', content: 'body'}]);
});

// These intentionally invalid calls are checked by tsc, never executed.
function contractTypeAssertions() {
    // @ts-expect-error route names are generated
    blogRequest('oldLogin');
    // @ts-expect-error a detail operation requires a path ID
    blogRequest('findNote');
    // @ts-expect-error public reads do not accept arbitrary write bodies
    blogRequest('listCategories', {body: {categoryTitle: 'x'}});
    // @ts-expect-error creation time is server-owned
    blogRequest('createTalk', {body: {talkTitle: 'x', content: 'y', createTime: '2000-01-01'}});
    // @ts-expect-error query names originate in Go
    blogRequest('listImages', {query: {oldFolder: 'x'}});
}
void contractTypeAssertions;
