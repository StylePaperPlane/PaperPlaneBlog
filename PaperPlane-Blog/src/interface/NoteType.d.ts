import type {NoteSummary} from '../features/blog-api/types';

// UI-only representation. Network fields come from generated Go contracts.
export interface NoteType extends Omit<NoteSummary, 'noteKey' | 'noteCategory' | 'noteTags'> {
    noteCategory: string;
    categoryTitle?: string;
    noteTags: number[];
    key: string;
    categories: string;
    content: string;
    noteKey: string
}
