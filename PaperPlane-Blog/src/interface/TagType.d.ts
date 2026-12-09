import type {Tag as ApiTag} from '../features/blog-api/types';
import {TreeDataNode} from "antd";

type Color = {
    toHexString: () => string
}
export interface TagLevelOne extends Omit<TreeDataNode, 'title'>, Omit<ApiTag, 'tagKey' | 'fatherTag'>{
    key: number;
    children: TagLevelTwo[]
}

//二级标签
export interface TagLevelTwo extends Omit<ApiTag, 'tagKey' | 'fatherTag'> {
    key: number;
    fatherTag: string;
}

export interface newTag {
    level: string
    title: string;
    key: number;
    color: Color;
    children?: TagLevelTwo[]
    fatherTag?: number
}