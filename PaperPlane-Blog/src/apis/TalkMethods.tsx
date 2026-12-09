import {blogRequest} from '../features/blog-api/request';
import type {SaveTalkRequest} from '../features/blog-api/types';
function getTalkList(query: {page?: number; pageSize?: number} = {}, signal?: AbortSignal) {return blogRequest('listTalks',{query,signal});}
function updateTalkById(body: SaveTalkRequest, id: number) {return blogRequest('saveTalk', {path:{id}, body});}
function delTalkById(id: number) {return blogRequest('deleteTalk', {path:{id}});}
function createTalk(body: SaveTalkRequest) {return blogRequest('createTalk', {body});}
export {getTalkList, updateTalkById, delTalkById, createTalk};
