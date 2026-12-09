import {expect, it} from 'vitest';
import {toNoteView, toNoteDetailView} from './noteView';
import type {NoteSummary} from './types';

const summary: NoteSummary = {
    noteKey: 123, noteTitle: '文章', noteCategory: 2, noteCategoryName: '技术', noteTags: '1,2,invalid,0',
    cover: '', description: '摘要', isTop: 0, status: 'public', createTime: null, updateTime: '2026-10-18 12:00:00', publishTime: '2026-10-18 12:00:00',
};
it('maps wire summaries into one consistent UI representation without inventing body data', () => {
    const view = toNoteView(summary);
    expect(view).toMatchObject({key: '123', noteKey: '123', noteCategory: '2', categories: '技术', noteTags: [1, 2], content: '', createTime: null});
    expect(summary.noteTags).toBe('1,2,invalid,0');
});
it('uses the required detail field for article rendering', () => {
    expect(toNoteDetailView({...summary, noteContent: '# 正文'}).content).toBe('# 正文');
});
