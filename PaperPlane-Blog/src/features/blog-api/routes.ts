// Generated from Core2 OpenAPI. Do not edit.
export const blogRoutes = {
    "getAnalyticsReport": {
        "method": "GET",
        "path": "/api/v2/admin/analytics",
        "binary": false
    },
    "deleteCategories": {
        "method": "DELETE",
        "path": "/api/v2/admin/categories",
        "binary": false
    },
    "createCategory": {
        "method": "POST",
        "path": "/api/v2/admin/categories",
        "binary": false
    },
    "saveCategory": {
        "method": "PATCH",
        "path": "/api/v2/admin/categories/{id}",
        "binary": false
    },
    "downloadImage": {
        "method": "GET",
        "path": "/api/v2/admin/files/{filename}",
        "binary": true
    },
    "deleteFriends": {
        "method": "DELETE",
        "path": "/api/v2/admin/friends",
        "binary": false
    },
    "createFriend": {
        "method": "POST",
        "path": "/api/v2/admin/friends",
        "binary": false
    },
    "listImageFolders": {
        "method": "GET",
        "path": "/api/v2/admin/image-folders",
        "binary": false
    },
    "createImageFolder": {
        "method": "POST",
        "path": "/api/v2/admin/image-folders",
        "binary": false
    },
    "deleteImages": {
        "method": "DELETE",
        "path": "/api/v2/admin/images",
        "binary": false
    },
    "listImages": {
        "method": "GET",
        "path": "/api/v2/admin/images",
        "binary": false
    },
    "uploadImage": {
        "method": "POST",
        "path": "/api/v2/admin/images",
        "binary": false
    },
    "moveImages": {
        "method": "PUT",
        "path": "/api/v2/admin/images/folder",
        "binary": false
    },
    "deleteNotes": {
        "method": "DELETE",
        "path": "/api/v2/admin/notes",
        "binary": false
    },
    "adminListNotes": {
        "method": "GET",
        "path": "/api/v2/admin/notes",
        "binary": false
    },
    "createNote": {
        "method": "POST",
        "path": "/api/v2/admin/notes",
        "binary": false
    },
    "adminSearchNotes": {
        "method": "POST",
        "path": "/api/v2/admin/notes/search",
        "binary": false
    },
    "adminFindNote": {
        "method": "GET",
        "path": "/api/v2/admin/notes/{id}",
        "binary": false
    },
    "patchNote": {
        "method": "PATCH",
        "path": "/api/v2/admin/notes/{id}",
        "binary": false
    },
    "getSettings": {
        "method": "GET",
        "path": "/api/v2/admin/settings",
        "binary": false
    },
    "updateSettings": {
        "method": "PUT",
        "path": "/api/v2/admin/settings",
        "binary": false
    },
    "deleteTags": {
        "method": "DELETE",
        "path": "/api/v2/admin/tags",
        "binary": false
    },
    "createTag": {
        "method": "POST",
        "path": "/api/v2/admin/tags/{level}",
        "binary": false
    },
    "createTalk": {
        "method": "POST",
        "path": "/api/v2/admin/talks",
        "binary": false
    },
    "deleteTalk": {
        "method": "DELETE",
        "path": "/api/v2/admin/talks/{id}",
        "binary": false
    },
    "saveTalk": {
        "method": "PATCH",
        "path": "/api/v2/admin/talks/{id}",
        "binary": false
    },
    "recordMusicPlay": {
        "method": "POST",
        "path": "/api/v2/analytics/music-plays",
        "binary": false
    },
    "recordAnalyticsVisit": {
        "method": "POST",
        "path": "/api/v2/analytics/visits",
        "binary": false
    },
    "listCategories": {
        "method": "GET",
        "path": "/api/v2/categories",
        "binary": false
    },
    "listFriends": {
        "method": "GET",
        "path": "/api/v2/friends",
        "binary": false
    },
    "listNotes": {
        "method": "GET",
        "path": "/api/v2/notes",
        "binary": false
    },
    "pageNotes": {
        "method": "GET",
        "path": "/api/v2/notes/page",
        "binary": false
    },
    "searchNotes": {
        "method": "POST",
        "path": "/api/v2/notes/search",
        "binary": false
    },
    "listTopNotes": {
        "method": "GET",
        "path": "/api/v2/notes/top",
        "binary": false
    },
    "findNote": {
        "method": "GET",
        "path": "/api/v2/notes/{id}",
        "binary": false
    },
    "getProfile": {
        "method": "GET",
        "path": "/api/v2/profile",
        "binary": false
    },
    "login": {
        "method": "POST",
        "path": "/api/v2/sessions",
        "binary": false
    },
    "challengeAccess": {
        "method": "POST",
        "path": "/api/v2/site-access/challenge",
        "binary": false
    },
    "verifyAccess": {
        "method": "POST",
        "path": "/api/v2/site-access/verify",
        "binary": false
    },
    "getSocial": {
        "method": "GET",
        "path": "/api/v2/social",
        "binary": false
    },
    "listTags": {
        "method": "GET",
        "path": "/api/v2/tags/{level}",
        "binary": false
    },
    "listTalks": {
        "method": "GET",
        "path": "/api/v2/talks",
        "binary": false
    }
} as const;
