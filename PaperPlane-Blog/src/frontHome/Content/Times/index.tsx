import './index.sass'
import {useCallback, useEffect, useMemo, useState} from "react";
import dayjs from "dayjs";
import {motion} from 'framer-motion';
import {ArrowRightOutlined, CalendarOutlined} from "@ant-design/icons";
import scrollToTop from "../../../utils/scrollToTop.tsx";
import {getNotes, searchNotes} from "../../../apis/NoteMethods.tsx";
import {getCategories} from "../../../apis/CategoryMethods.tsx";
import {useNavigate} from "react-router-dom";
import {NoteType} from "../../../interface/NoteType";
import {CategoriesType} from "../../../interface/CategoriesType";
import {toNoteView} from '../../../features/blog-api/noteView';

import {usePagedFeed} from '../../../features/pagination/usePagedFeed';
import LoadMore from '../../../features/pagination/LoadMore';
type ArchiveNote = NoteType;

type ArchiveCategory = {
    key: string;
    title: string;
    introduce: string;
    color: string;
    count: number;
};

const fallbackColors = ['#27a6cc', '#80bfd4', '#fcc5c5', '#79799a', '#303d67'];
const formatNoteDate = (note: ArchiveNote) => dayjs(note.publishTime || note.createTime || note.updateTime);
const getCategoryKey = (category: CategoriesType) => String(category.categoryKey ?? category.key);
const getNoteKey = (note: ArchiveNote) => String(note.noteCategory ?? 'uncategorized');

const Times = () => {
    const [totalNotes, setTotalNotes] = useState(0);
    const [categories, setCategories] = useState<CategoriesType[]>([]);
    const [activeCategory, setActiveCategory] = useState('all');
    const navigate = useNavigate();

    useEffect(() => {
        scrollToTop();

        Promise.all([
            getNotes({pageSize: 1}),
            getCategories().catch(() => ({data: {data: []}}))
        ]).then(([notesRes, categoriesRes]) => {
            setTotalNotes(notesRes.data.total);
            setCategories(categoriesRes.data.data || []);
        }).catch(() => {
            setTotalNotes(0);
            setCategories([]);
        });
    }, []);

    const categoryMap = useMemo(() => {
        const map = new Map<string, CategoriesType>();

        categories.forEach(category => {
            [category.categoryKey, String(category.key), category.categoryTitle].forEach(key => {
                if (key !== undefined && key !== null && key !== '') map.set(String(key), category);
            });
        });

        return map;
    }, [categories]);

    const archiveCategories = useMemo<ArchiveCategory[]>(() => categories.map((category, index) => ({
        key: getCategoryKey(category), title: category.categoryTitle || '未命名分类',
        introduce: category.introduce || '这个分类暂时还没有简介',
        color: category.color || fallbackColors[index % fallbackColors.length], count: category.noteCount,
    })), [categories]);
    const activeCategoryInfo = archiveCategories.find(category => category.key === activeCategory);
    const selectedTitle = activeCategoryInfo?.title;
    const loader = useCallback(async (page: number, signal: AbortSignal) => {
        const res = activeCategory === 'all'
            ? await getNotes({page, pageSize: 20}, signal)
            : await searchNotes({categories: selectedTitle, page, pageSize: 20}, signal);
        return {...res.data, data: res.data.data.map(toNoteView)};
    }, [activeCategory, selectedTitle]);
    const feed = usePagedFeed(loader, activeCategory === 'all' || Boolean(selectedTitle));
    const filteredNotes = feed.items;

    return <>
        <div className='TimesContainer' data-feed-viewport>
            <motion.header
                className="archiveHero"
                initial={{opacity: 0, y: 24}}
                animate={{opacity: 1, y: 0}}
                transition={{duration: 0.6}}
            >
                <div>
                    <span className="archiveEyebrow">Archive</span>
                    <h1>归档</h1>
                </div>
                <div className="archiveSummary">
                    <strong>{archiveCategories.length}</strong>
                    <span>个分类</span>
                    <strong>{totalNotes}</strong>
                    <span>篇文章</span>
                </div>
            </motion.header>

            <main className="archiveIndex">
                <motion.section
                    className="archiveCategoryBoard"
                    initial={{opacity: 0, y: 18}}
                    animate={{opacity: 1, y: 0}}
                    transition={{duration: 0.45, delay: 0.08}}
                >
                    <div className="archiveSectionTitle">
                        <span>分类</span>
                        <strong>{activeCategory === 'all' ? '全部文章' : activeCategoryInfo?.title}</strong>
                    </div>
                    <div className="archiveCategoryList">
                        <button
                            type="button"
                            className={`archiveCategoryName ${activeCategory === 'all' ? 'isActive' : ''}`}
                            onClick={() => setActiveCategory('all')}
                        >
                            <span className="categoryMark allMark" />
                            <span className="categoryText">全部</span>
                            <span className="categoryCount">{totalNotes}</span>
                        </button>
                        {archiveCategories.map(category => (
                            <button
                                type="button"
                                className={`archiveCategoryName ${activeCategory === category.key ? 'isActive' : ''}`}
                                key={category.key}
                                onClick={() => setActiveCategory(category.key)}
                                title={category.introduce}
                            >
                                <span className="categoryMark" style={{backgroundColor: category.color}} />
                                <span className="categoryText">{category.title}</span>
                                <span className="categoryCount">{category.count}</span>
                            </button>
                        ))}
                    </div>
                </motion.section>

                <motion.section
                    className="archiveTitleBoard"
                    initial={{opacity: 0, y: 18}}
                    animate={{opacity: 1, y: 0}}
                    transition={{duration: 0.45, delay: 0.14}}
                >
                    <div className="archiveSectionTitle">
                        <span>文章</span>
                        <strong>{feed.total} 篇</strong>
                    </div>
                    <div className="archiveTitleList">
                        {filteredNotes.length ? filteredNotes.map((note, index) => {
                            const date = formatNoteDate(note);
                            const category = categoryMap.get(getNoteKey(note));
                            const categoryColor = category?.color || '#79799a';

                            return (
                                <button
                                    type="button"
                                    className="archiveTitleRow"
                                    key={note.noteKey || note.key}
                                    onClick={() => navigate(`/article/${note.noteKey || note.key}`)}
                                >
                                    <span className="archiveTitleIndex">{String(index + 1).padStart(2, '0')}</span>
                                    <span className="archiveTitleDot" style={{backgroundColor: categoryColor}} />
                                    <span className="archiveTitleMain">{note.noteTitle}</span>
                                    <span className="archiveTitleDate">
                                        <CalendarOutlined />
                                        {date.format('YYYY-MM-DD')}
                                    </span>
                                    <ArrowRightOutlined className="archiveArrow" />
                                </button>
                            );
                        }) : !feed.loading && !feed.error ? (
                            <div className="archiveEmpty">这个分类暂时没有文章</div>
                        ) : null}
                    </div>
                    <LoadMore {...feed} onMore={feed.loadMore}/>
                </motion.section>
            </main>
        </div>
    </>;
}

export default Times;
