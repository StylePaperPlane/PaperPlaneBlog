import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import {blogRequest} from '../../features/blog-api/request';
import { Dispatch } from 'react';
import UserState from "../../interface/UserState";
import UserData from "../../interface/UserData";
import {SocialType} from "../../interface/SocialType";
import {resolveImageUrl} from "../../utils/imageUrl.ts";

const normalizeBrandName = (value?: string) => {
    if (!value) return '';

    return value.replace(/LinMo/gi, 'PaperPlane');
};

const initialState: UserState = {
    token: localStorage.getItem('core2AdminToken') || null,
    avatar: '',
    name: 'PaperPlane',
    social: null,
    blogTitle: 'PaperPlane'
};

const userSlice = createSlice({
    name: 'user',
    initialState,
    reducers: {
        setToken: (state: UserState, action: PayloadAction<{ token: string }>) => {
            state.token = action.payload.token;
            localStorage.setItem('core2AdminToken', action.payload.token);
        },
        setUserInfo: (state: UserState,action: PayloadAction<{avatar:string,name:string,blogTitle: string}>) => {
            state.avatar = action.payload.avatar;
            state.name = normalizeBrandName(action.payload.name) || 'PaperPlane';
            state.blogTitle = normalizeBrandName(action.payload.blogTitle) || 'PaperPlane'
        },
        setSocial: (state: UserState,action: PayloadAction<SocialType>) => {
            state.social = action.payload
        }
    },
});

const { setToken,setUserInfo,setSocial } = userSlice.actions;
const userReducer = userSlice.reducer;

const fetchToken = (data: UserData) => {
    return async (dispatch: Dispatch<PayloadAction<{ token: string }>>) => {
        const res = await blogRequest('login', {body:data});
        const token = res.data.data;
        dispatch(setToken({ token: token}));
        return res.status;
    };
};

const fetchUserInfo = () => {
    return async (dispatch: Dispatch<PayloadAction<{avatar:string,name:string,blogTitle:string}>>) => {
        try{
            const userinfo = await blogRequest('getProfile')
            const res = {
                avatar: resolveImageUrl(userinfo.data.data.userAvatar),
                name: userinfo.data.data.blogAuthor,
                blogTitle: userinfo.data.data.blogTitle
            }
            dispatch(setUserInfo(res))
        }catch {
            // Keep the current profile while the public read recovers.
        }
    }
}

const fetchSocial = () => {
    return async (dispatch: Dispatch<PayloadAction<SocialType>>) => {
        try {
            const social = await blogRequest('getSocial')
            dispatch(setSocial(social.data.data))
        }catch (error){
            console.error('Failed to fetch social');
        }
    }
}


export { setToken, fetchToken,fetchUserInfo,fetchSocial };
export default userReducer;
