import {toNoteView} from '../../../features/blog-api/noteView';
import './index.sass'
import {usePagedFeed} from '../../../features/pagination/usePagedFeed';
import LoadMore from '../../../features/pagination/LoadMore';
import {Avatar} from "antd";
import {useEffect, useState} from "react";
import {useSelector} from "react-redux";
import UserState from "../../../interface/UserState";
import {motion} from 'framer-motion';
import {NoteType} from "../../../interface/NoteType";
import {categoryList} from "../../../store/components/categories.tsx";
import type {RootState} from "../../../store";
import Article from "./Article.tsx";
import {useNavigate} from "react-router-dom";
import {getNotePage, getTopNotes} from "../../../apis/NoteMethods.tsx";
import {resolveImageUrl} from "../../../utils/imageUrl.ts";
import dayjs from "dayjs";
import {renderNoteTags} from "../../../apis/TagMethods.tsx";
import HeroIdentity from './HeroIdentity';
import {useHeroRevealMotion} from './useHeroRevealMotion';


async function loadHomePage(page: number, signal: AbortSignal) {
    const res = await getNotePage({page, pageSize: 6}, signal);
    return {...res.data, data: res.data.data.map(toNoteView)};
}

const ContentHome = () => {
    const [currentTop,setCurrentTop] = useState(0)
    const feed = usePagedFeed(loadHomePage);
    const [viewportHeight, setViewportHeight] = useState(() => window.innerHeight);
    const [viewportWidth, setViewportWidth] = useState(() => window.innerWidth);
    const avatar = useSelector((state:{user:UserState}) => state.user.avatar)
    const name = useSelector((state:{user:UserState}) => state.user.name)
    const navigate = useNavigate()
    const otherArticles = feed.items;
    const [topArticles,setTopArticles] = useState<NoteType[]>([])
    const Categories = useSelector((state: { categories: categoryList }) => state.categories.categories);
    const tagList = useSelector((state: RootState) => state.tags.tag)
    const social = useSelector((state:{user:UserState}) => state.user.social)
    const author =  useSelector((state: { user: UserState }) => state.user.name);
    const {
        contentScale,
        coverScale,
        heroMaskStyle,
    } = useHeroRevealMotion({viewportHeight, viewportWidth});

    useEffect(() => {
        const handleResize = () => {
            setViewportHeight(window.innerHeight);
            setViewportWidth(window.innerWidth);
        };
        window.addEventListener('resize', handleResize);
        return () => window.removeEventListener('resize', handleResize);
    }, []);

    useEffect(() => {
        if(topArticles.length === 0)
            return;
        const timer = setInterval(() => {
            setCurrentTop(prevTop => (prevTop + 1) % topArticles.length);
        }, 3000);
        return () => clearInterval(timer);
    },[topArticles.length])

    useEffect(() => {
        getTopNotes({pageSize: 6}).then(res => {
            setTopArticles(res.data.data.map(toNoteView))
        }).catch(() => setTopArticles([]))
    }, []);
    const handleScrollDown = () => {
        window.scrollTo({
            top: window.innerHeight,
            behavior: 'smooth'
        });
    }
    const groupedArticles = otherArticles.reduce((groups, article) => {
        const month = dayjs(article.publishTime || article.createTime).format('YYYY 年 MM 月');
        if (!groups[month]) {
            groups[month] = [];
        }
        groups[month].push(article);
        return groups;
    }, {} as Record<string, NoteType[]>);

    return <div className="HomeRevealShell" data-feed-viewport>
        <motion.div
            className="SelfDescription"
            style={heroMaskStyle}
        >
            <motion.div
                className="HeroBackdrop"
                style={{scale: coverScale}}
                aria-hidden="true"
            />
            <HeroIdentity author={author} avatar={avatar} social={social}/>
            <motion.button
                type="button"
                className="HeroScrollCue"
                aria-label="向下浏览文章"
                onClick={handleScrollDown}
                initial={{ opacity: 0, y: 30 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 1 }}
            >
                <i className="iconfont icon-rcd-angle-double-down upAndDown" aria-hidden="true"/>
            </motion.button>
        </motion.div>
        <motion.div className="HomeContentLayer" style={{scale: contentScale}}>
            <div className="ContentContainer">
                {topArticles.length>0&&<div className="TopArticle" onClick={() => navigate(`/article/${topArticles[currentTop]?.key}`)}>
                    <div className="TopCover">
                        {topArticles.map((item,index) => (
                            <img
                                src={resolveImageUrl(item.cover)}
                                key={item.key}
                                className={currentTop === index ? 'fade-in-out show' : 'fade-in-out'}
                            />
                        ))}

                        <span className="thumbnail-screen"></span>
                        <div className="topDots">
                            {topArticles.map((item,index) => <div className={`topDot ${currentTop===index&&'dotCurrent'}`} key={item.key} onMouseEnter={()=>setCurrentTop(index)}></div>)}
                        </div>
                    </div>
                    <div className="topContent">
                        <h4># {Categories.find(item => item.categoryKey === Number(topArticles[currentTop]?.noteCategory))?.categoryTitle}</h4>
                        <h3 className="contentTitle">{topArticles[currentTop]?.noteTitle}</h3>
                        <p> {topArticles[currentTop]?.description}</p>
                        <div className='tags' style={{ width: '100%', marginTop: '10px' }}>
                            {renderNoteTags(topArticles[currentTop]?.noteTags, tagList)}
                        </div>
                        <div className="topFooter">
                            <Avatar src={avatar} size={40} style={{marginRight:10}}/>
                            <span style={{marginRight:10}}>{name}</span>
                            <span style={{fontSize:13,color:'var(--font-p-color)'}} className='post-date'><i className="iconfont icon-naozhong icon" style={{fontSize: 22, display: 'inline',verticalAlign: 'sub'}}></i>发布于 2024.03.02</span>
                        </div>
                    </div>
                </div>}


            {/*  其他文章  */}
                <div style={{width:'78%'}}>
                    <div className='allContent'>文章</div>
                </div>

                <div className="allArticles">
                    {Object.entries(groupedArticles).map(([month, articles]) => (
                        <section className="ArticleMonthGroup" key={month}>
                            <div className="ArticleMonthLabel">{month}</div>
                            <div className="ArticleMonthItems">
                                {articles.map((item,index) => (
                                    <Article item={item} index={index} Categories={Categories} name={name} tagList={tagList} key={item.key}/>
                                ))}
                            </div>
                        </section>
                    ))}
                </div>
                <LoadMore {...feed} onMore={feed.loadMore}/>

            </div>
        </motion.div>
        <div className="HomeRevealScrollSpace"></div>
    </div>
}

export default ContentHome
