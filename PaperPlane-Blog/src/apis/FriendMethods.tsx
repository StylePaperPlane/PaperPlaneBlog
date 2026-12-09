import {blogRequest} from '../features/blog-api/request';
import type {CreateFriendRequest} from '../features/blog-api/types';
function getFriendsList() {return blogRequest('listFriends');}
function delFriends(body: number[]) {return blogRequest('deleteFriends', {body});}
function addFriend(body: CreateFriendRequest) {return blogRequest('createFriend', {body});}
export {getFriendsList, delFriends, addFriend};
