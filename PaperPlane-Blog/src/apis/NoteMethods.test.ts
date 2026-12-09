import {afterEach, expect, it} from 'vitest';
import type {AxiosAdapter} from 'axios';
import http from './axios';
import {createNote, updateNote, searchNotes} from './NoteMethods';

const original = http.defaults.adapter;
afterEach(() => {http.defaults.adapter = original;});
it('sends distinct create and patch commands without client-owned audit timestamps', async () => {
    const sent: {method?: string; body: Record<string, unknown>}[] = [];
    const adapter: AxiosAdapter = async config => {
        sent.push({method: config.method, body: JSON.parse(config.data)});
        return {status: 200, statusText: 'OK', headers: {}, config, data: {code: 200, data: null}};
    };
    http.defaults.adapter = adapter;
    const input = {noteTitle: 'title', noteContent: 'body', noteCategory: '2', noteTags: '', isTop: 0 as const, status: 'public' as const, cover: '', description: '', publishTime: '2026-10-18 12:00:00'};
    await createNote(input); await updateNote('123', input);
    expect(sent.map(v => v.method)).toEqual(['post', 'patch']);
    for (const {body} of sent) {
        expect(body.noteCategory).toBe(2);
        expect(body).not.toHaveProperty('createTime'); expect(body).not.toHaveProperty('updateTime');
    }
});
it('normalizes search form time ranges to the canonical contract', async () => {
    let body: Record<string, unknown> = {};
    http.defaults.adapter = async config => {body = JSON.parse(config.data); return {status: 200, statusText: 'OK', headers: {}, config, data: {code: 200, data: []}};};
    await searchNotes({time: ['2026-10-18', '2026-10-19'], top: -1});
    expect(body).toEqual({top: -1, startTime: '2026-10-18 00:00:00', endTime: '2026-10-19 00:00:00'});
});
