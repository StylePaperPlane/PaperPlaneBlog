import {createSlice, PayloadAction} from '@reduxjs/toolkit';
import {getNotes} from '../../apis/NoteMethods';
import type {AppDispatch} from '..';
interface noteList {noteCount: number}
const slice = createSlice({name: 'Note', initialState: {noteCount: 0} satisfies noteList, reducers: {
    setNoteCount: (state, action: PayloadAction<number>) => {state.noteCount = action.payload;},
}});
const fetchNoteList = () => async (dispatch: AppDispatch) => {
    try {const response = await getNotes({pageSize: 1});dispatch(slice.actions.setNoteCount(response.data.total));}
    catch { /* Retain the last successful count during transient failures. */ }
};
export {fetchNoteList};
export type {noteList};
export default slice.reducer;
