import {blogRequest} from '../features/blog-api/request';
import type {CreateTagRequest} from '../features/blog-api/types';
import {TagLevelOne, TagLevelTwo} from "../interface/TagType";
import React from "react";
import {Tag} from "antd";

type RenderTagNode = (TagLevelOne | TagLevelTwo) & {
    tagKey?: number;
    children?: RenderTagNode[];
};

type addNewTagOne = Pick<CreateTagRequest, 'title' | 'color'>;
type addNewTagTwo = Required<CreateTagRequest>;
// 获取一级标签
async function getTagOne() {
    try {
        const response = await blogRequest('listTags', {path:{level:1}});
        return response.data.data.map((item) => ({
            key: item.tagKey,
            title: item.title,
            level: item.level,
            color: item.color,
            children: []
        }));
    } catch (error) {
        console.error("Error fetching tag one data:", error);
        return [];
    }
}
// 新增一级标签
function addTagOne(newTag: addNewTagOne){
    return blogRequest('createTag', {path:{level:1}, body:newTag})
}
// 获取二级标签
async function getTagTwo() {
    try {
        const response = await blogRequest('listTags', {path:{level:2}});
        return response.data.data.map((item) => ({
            key: item.tagKey,
            title: item.title,
            level: item.level,
            color: item.color,
            fatherTag: item.fatherTag || ''
        }));
    } catch (error) {
        console.error("Error fetching tag two data:", error);
        return []; // or handle error as needed
    }
}
// 新增二级标签
async function addTagTwo(newTag: addNewTagTwo){
    return blogRequest('createTag', {path:{level:2}, body:newTag})
}
// 建立标签嵌套树
function buildTagTree(tagOneData: TagLevelOne[],tagTwoData: TagLevelTwo[]){
    return tagOneData.map(item => {
        item.children = tagTwoData.filter(child => child.fatherTag === item.title);
        return item;
    });
}
// 初始化树
async function initTree(){
    const tagOneData: TagLevelOne[] = await getTagOne();
    const tagTwoData: TagLevelTwo[] = await getTagTwo();
    return buildTagTree(tagOneData,tagTwoData)
}
// 删除标签
function delTag(selectedKeys: React.Key[], roots: TagLevelOne[]) {
    const selected = new Set(selectedKeys.map(Number));
    const levelOne = roots.filter(tag => selected.has(tag.key)).map(tag => tag.key);
    const levelTwo = roots.flatMap(tag => tag.children).filter(tag => selected.has(tag.key)).map(tag => tag.key);
    return blogRequest('deleteTags', {body:{levelOne,levelTwo}})
}

function renderNoteTags(noteTags: number[] = [], tagList: RenderTagNode[] = []){
    return noteTags.map(noteTag => {
        let color: string | undefined;
        let name: string | undefined;
        tagList.forEach((tag) => {
            const tagKey = tag.tagKey ?? tag.key;
            if (tagKey === noteTag) {
                color = tag.color;
                name = tag.title;
            } else if (tag.children) {
                const child = tag.children.find(child => (child.tagKey ?? child.key) === noteTag);
                if (child) {
                    color = child.color ?? tag.color;
                    name = child.title;
                }
            }
        });

        if (!name || name.trim().toLowerCase() === 'default') {
            return null;
        }

        return (
            <Tag color={color} key={noteTag} style={{margin:5}}>
                {name}
            </Tag>
        );
    })
}

export {getTagOne,getTagTwo,buildTagTree,delTag,initTree,addTagOne,addTagTwo,renderNoteTags}
