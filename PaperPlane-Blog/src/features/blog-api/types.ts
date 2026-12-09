import type {components, operations} from './schema';

export type NoteSummary = components['schemas']['NoteSummary'];
export type NoteDetail = components['schemas']['NoteDetail'];
export type CreateNoteRequest = components['schemas']['CreateNoteRequest'];
export type PatchNoteRequest = components['schemas']['PatchNoteRequest'];
export type SearchNotesRequest = components['schemas']['SearchNotesRequest'];
export type NoteStatus = NoteSummary['status'];
export type NoteListResponse = operations['listNotes']['responses'][200]['content']['application/json'];
export type NoteDetailResponse = operations['findNote']['responses'][200]['content']['application/json'];
export type EmptyResponse = components['schemas']['EmptyResponse'];

export type Category = components['schemas']['Category'];
export type SaveCategoryRequest = components['schemas']['SaveCategoryRequest'];
export type Tag = components['schemas']['Tag'];
export type CreateTagRequest = components['schemas']['CreateTagRequest'];
export type DeleteTagsRequest = components['schemas']['DeleteTagsRequest'];
export type Talk = components['schemas']['Talk'];
export type SaveTalkRequest = components['schemas']['SaveTalkRequest'];
export type Friend = components['schemas']['Friend'];
export type CreateFriendRequest = components['schemas']['CreateFriendRequest'];
export type Profile = components['schemas']['Profile'];
export type Social = components['schemas']['Social'];
export type Settings = components['schemas']['Settings'];
export type UpdateSettingsRequest = components['schemas']['UpdateSettingsRequest'];
export type Image = components['schemas']['Image'];
export type ImageFolder = components['schemas']['ImageFolder'];
export type MoveImagesRequest = components['schemas']['MoveImagesRequest'];
export type CreateFolderRequest = components['schemas']['CreateFolderRequest'];
export type LoginRequest = components['schemas']['LoginRequest'];
export type AccessChallenge = components['schemas']['AccessChallenge'];
export type VerifyAccessRequest = components['schemas']['VerifyAccessRequest'];
export type VerifiedAccess = components['schemas']['VerifiedAccess'];
export type ProtectionResponse = components['schemas']['ProtectionResponse'];

export type SiteSettings = components['schemas']['SiteSettings'];
