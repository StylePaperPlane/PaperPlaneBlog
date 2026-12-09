import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import {getTagOne, getTagTwo, buildTagTree} from '../../apis/TagMethods';
import { Dispatch } from 'react';
import {TagLevelOne} from "../../interface/TagType";


interface Tag {
    tag: TagLevelOne[],
    tagCount: number
}

const init: Tag = {
    tag: [],
    tagCount: 0
}


const tagSlice = createSlice({
    name: "tags",
    initialState: init,
    reducers: {
        setTags: (state,action:PayloadAction<TagLevelOne[]>) => {
            state.tag = action.payload
        },
        setTagCount: (state,action) => {
            state.tagCount = action.payload
        }
    }
})

const fetchTags = () => {
    return async (dispatch:Dispatch<PayloadAction<TagLevelOne[]>>) => {
        const [tagone, tagtwo] = await Promise.all([getTagOne(), getTagTwo()]);
        const tree = buildTagTree(tagone,tagtwo);

        const tagCount = tagone.length + tagtwo.length

        dispatch(setTagCount(tagCount))
        dispatch(setTags(tree))

    }
}

const {setTags,setTagCount} = tagSlice.actions
const tagReducer = tagSlice.reducer


export {setTags,fetchTags}
export default tagReducer