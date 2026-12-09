import type React from 'react';
import {blogRequest} from '../features/blog-api/request';
import type {SaveCategoryRequest} from '../features/blog-api/types';
function getCategories() {return blogRequest('listCategories');}
function delCategory(key: number) {return blogRequest('deleteCategories', {body:[key]});}
function delAllCategory(keys: React.Key[]) {return blogRequest('deleteCategories', {body:keys.map(Number)});}
function addCategory(body: SaveCategoryRequest) {return blogRequest('createCategory', {body});}
function updateCategory(body: SaveCategoryRequest, id: number) {return blogRequest('saveCategory', {path:{id}, body});}
export {getCategories, delCategory, delAllCategory, addCategory, updateCategory};
