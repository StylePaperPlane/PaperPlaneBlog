import {blogRequest} from '../features/blog-api/request';
function getImageList(folderName?: string) {return blogRequest('listImages', {query:{folderName}});}
function delImages(body: string[]) {return blogRequest('deleteImages', {body});}
function uploadImages(body: FormData) {return blogRequest('uploadImage', {body});}
function getImageFolders() {return blogRequest('listImageFolders');}
function createImageFolder(folderName: string) {return blogRequest('createImageFolder', {body:{folderName}});}
function moveImagesToFolder(imageUrls: string[], folderName: string) {return blogRequest('moveImages', {body:{imageUrls, folderName}});}
export {getImageList, delImages, uploadImages, getImageFolders, createImageFolder, moveImagesToFolder};
