import './index.sass'
import { useCallback, useEffect } from "react";
import {useNavigate, useParams} from "react-router-dom";
import { useSelector } from "react-redux";
import { categoryList } from "../../../store/components/categories.tsx";
import {NoteType} from "../../../interface/NoteType";
import { motion } from "framer-motion";
import dayjs from "dayjs";
import scrollToTop from "../../../utils/scrollToTop.tsx";
import {searchNotes} from "../../../apis/NoteMethods.tsx";
import {usePagedFeed} from '../../../features/pagination/usePagedFeed';
import LoadMore from '../../../features/pagination/LoadMore';
import LazyImage from "../../../components/LazyImage";
import {toNoteView} from '../../../features/blog-api/noteView';
const Categories = () => {
    const { id } = useParams();
    const categories = useSelector((state: { categories: categoryList }) => state.categories.categories);
    const navigate = useNavigate()

    const category = categories.find(item => item.pathName === id);
    const categoryTitle = category?.categoryTitle ?? '';
    const loader = useCallback(async (page: number, signal: AbortSignal) => {
        const res = await searchNotes({categories: categoryTitle, page, pageSize: 6}, signal);
        return {...res.data, data: res.data.data.map(toNoteView)};
    }, [categoryTitle]);
    const feed = usePagedFeed(loader, Boolean(category));
    const articleList = feed.items;
    useEffect(() => {scrollToTop();}, [id]);

    return (
        <div className="CategoriesContainer" data-feed-viewport>
            <h2>分类-{categoryTitle}</h2>
            <h3>共有{feed.total}篇文章</h3>
            <ul className='ArticleList'>
                {articleList.map((item: NoteType,index) =>
                    <motion.div
                        key={item.noteKey}
                        initial={{ opacity: 0, y: -20 }}
                        animate={{ opacity: 1, y: 0 }}
                        transition={{ duration: 0.1, delay: Math.min(index % 6 * 0.2, 0.6) ,ease: "linear"}}
                        className="article"
                        onClick={() => navigate(`/article/${item.noteKey}`)}
                    >
                    <li>
                        <LazyImage src={item.cover}/>
                        <div className='article'>
                            <div className="articleTop">
                                <h2>{item.noteTitle}</h2>
                                {item.isTop===1&&<span><i
                                    className="iconfont icon-tuding" style={{fontSize: 23,color:'#27a6cc'}}></i></span>}
                            </div>
                            <p>{item.description}</p>
                            <div className='articleFooter'><span style={{fontSize:13,color:'var(--font-p-color)'}} className='post-date'><i className="iconfont icon-naozhong icon" style={{fontSize: 22, display: 'inline',verticalAlign: 'sub'}}></i>发布于 {dayjs(item.updateTime).format('YYYY-MM-DD')}</span>
                                <span style={{color:'#27a6cc',float:'right'}}>阅读全文→</span>
                            </div>
                        </div>
                    </li>
                </motion.div>)}
            </ul>
            <LoadMore {...feed} onMore={feed.loadMore}/>
        </div>
    );
}

export default Categories;
