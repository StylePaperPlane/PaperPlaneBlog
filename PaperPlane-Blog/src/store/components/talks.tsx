import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import {Talk} from "../../interface/TalkType";
import { Dispatch } from 'react';
import {getTalkList} from "../../apis/TalkMethods.tsx";

const talkSlice = createSlice({
    name: "talks",
    initialState: {
        talks: [] as Talk[]
    },
    reducers: {
        setTalks: (state,action:PayloadAction<Talk[]>) => {
            state.talks = action.payload
        }
    }
})

const {setTalks} = talkSlice.actions
const talksReducer = talkSlice.reducer

const fetchTalks = () => {
    return async (dispatch:Dispatch<PayloadAction<Talk[]>>) => {
        getTalkList().then((res) => {
            dispatch(setTalks(res.data.data))
        }).catch(()=>{
        })
    }
}

export {setTalks,fetchTalks}
export default talksReducer
