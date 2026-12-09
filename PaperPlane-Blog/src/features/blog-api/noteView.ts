import type {NoteSummary, NoteDetail} from './types';
import type {NoteType} from '../../interface/NoteType';

export function toNoteView(note: NoteSummary): NoteType {
    return {
        ...note,
        key: String(note.noteKey), noteKey: String(note.noteKey), noteCategory: String(note.noteCategory),
        categories: note.noteCategoryName, categoryTitle: note.noteCategoryName,
        noteTags: note.noteTags ? note.noteTags.split(',').map(Number).filter(id => Number.isSafeInteger(id) && id > 0) : [],
        content: '',
    };
}
export function toNoteDetailView(note: NoteDetail): NoteType {
    return {...toNoteView(note), content: note.noteContent};
}
