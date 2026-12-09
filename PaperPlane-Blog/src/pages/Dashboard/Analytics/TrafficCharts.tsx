import type {AnalyticsReport} from './useAnalyticsReport';

const number = new Intl.NumberFormat('zh-CN');

export function DailyTraffic({days}: {days: AnalyticsReport['days']}) {
    const step = Math.max(1, Math.ceil(Math.max(0, ...days.map(day => day.count)) / 4));
    const points = days.map((day, index) => ({...day, x: 64 + index * 76, y: 168 - day.count * 146 / (step * 4)}));
    return <section className="analytics-panel">
        <h2>近七天访问流量</h2>
        <svg className="analytics-line-chart" viewBox="0 0 560 202" role="img" aria-label="近七天每日访问次数">
            {Array.from({length: 5}, (_, i) => {
                const y = 168 - i * 36.5;
                return <g key={i}><line x1="64" x2="520" y1={y} y2={y}/><text x="56" y={y + 4} textAnchor="end">{number.format(i * step)}</text></g>;
            })}
            <polyline points={points.map(({x,y}) => `${x},${y}`).join(' ')}/>
            {points.map(({x, y, count, date}) => <g key={date}>
                <circle cx={x} cy={y} r="4"><title>{date} · {number.format(count)} 次</title></circle>
                <text x={x} y="190" textAnchor="middle">{date.slice(5)}</text>
            </g>)}
        </svg>
        <ul className="analytics-accessible-values">
            {days.map(({date, count}) => <li key={date}>{date}，{number.format(count)} 次访问</li>)}
        </ul>
    </section>;
}

export function ArticleRanking({articles}: {articles: AnalyticsReport['articles']}) {
    const highest = Math.max(1, articles[0]?.lifetime ?? 0);
    return <section className="analytics-panel">
        <h2>文章历史访问排行</h2>
        {articles.length ? <ol className="analytics-ranking">
            {articles.map(({id, title, lifetime}) => <li key={id}>
                <div><span title={title}>{title}</span><strong>{number.format(lifetime)}</strong></div>
                <div className="analytics-ranking-track" aria-hidden="true">
                    <span style={{width: `${100 * lifetime / highest}%`}}/>
                </div>
            </li>)}
        </ol> : <p className="analytics-empty">暂无文章</p>}
    </section>;
}
