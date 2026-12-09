import {blogRequest} from '../features/blog-api/request';
import type React from 'react';
import dayjs from 'dayjs';
import type {CreateNoteRequest, PatchNoteRequest, SearchNotesRequest, NoteStatus} from '../features/blog-api/types';

type NoteInput = Omit<CreateNoteRequest, 'noteCategory'> & {noteCategory: number | string};
export type SearchInput = Omit<SearchNotesRequest, 'top'> & {top?: -1 | 0 | 1; time?: unknown};
function searchBody(input: SearchInput) {
    const {time, ...filters} = input;
    return {
        ...filters,
        ...(Array.isArray(time) && time.length === 2 ? {
            startTime: dayjs(time[0]).format('YYYY-MM-DD HH:mm:ss'),
            endTime: dayjs(time[1]).format('YYYY-MM-DD HH:mm:ss'),
        } : {}),
    };
}
type PageQuery = Pick<SearchNotesRequest, 'page' | 'pageSize'>;
function getNotes(query: PageQuery = {}, signal?: AbortSignal) {return blogRequest('listNotes',{query,signal});}
function getAdminNotes(query: PageQuery = {}, signal?: AbortSignal) {return blogRequest('adminListNotes',{query,signal});}
function getNoteById(id: string) {return blogRequest('findNote', {path:{id:Number(id)}});}
function getAdminNoteById(id: string) {return blogRequest('adminFindNote', {path:{id:Number(id)}});}
function delNote(id: number) {return blogRequest('deleteNotes', {body:[id]});}
function delAllNotes(ids: React.Key[]) {return blogRequest('deleteNotes', {body:ids.map(Number)});}
function updateNoteStatus(body: {isTop: 0 | 1; status: NoteStatus; publishTime?: string}, id: string) {
    return blogRequest('patchNote', {path:{id:Number(id)},body});
}
function updateNote(id: string, data: NoteInput) {
    return blogRequest('patchNote', {path:{id:Number(id)}, body:{...data, noteCategory:Number(data.noteCategory)} satisfies PatchNoteRequest});
}
function createNote(data: NoteInput) {
    return blogRequest('createNote', {body:{...data, noteCategory:Number(data.noteCategory)} satisfies CreateNoteRequest});
}
function searchNotes(data: SearchInput, signal?: AbortSignal) {return blogRequest('searchNotes', {body:searchBody(data),signal});}
function searchAdminNotes(data: SearchInput, signal?: AbortSignal) {return blogRequest('adminSearchNotes', {body:searchBody(data),signal});}
function getNotePage(query: PageQuery = {}, signal?: AbortSignal) {return blogRequest('pageNotes', {query,signal});}
function getTopNotes(query: PageQuery = {}, signal?: AbortSignal) {return blogRequest('listTopNotes', {query,signal});}
export {getNotes, getAdminNotes, getNoteById, getAdminNoteById, delNote, delAllNotes, updateNoteStatus, updateNote, createNote, searchNotes, searchAdminNotes, getNotePage, getTopNotes};
