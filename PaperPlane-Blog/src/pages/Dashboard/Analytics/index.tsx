import {Alert, Button, Spin} from 'antd';
import {ReloadOutlined} from '@ant-design/icons';
import DashboardToolbar from '../ui/DashboardToolbar';
import {useAnalyticsReport} from './useAnalyticsReport';
import {DailyTraffic, ArticleRanking} from './TrafficCharts';
import {TrafficTable} from './TrafficTable';
import './index.sass';

const number = new Intl.NumberFormat('zh-CN');

export default function Analytics() {
    const {report, loading, error, refresh} = useAnalyticsReport();
    return <div className="analytics-page">
        <DashboardToolbar title="访问概览" actions={<Button icon={<ReloadOutlined/>} loading={loading} onClick={refresh}>刷新</Button>}/>
        {error && <Alert type="error" showIcon message="统计数据加载失败" action={<Button onClick={refresh}>重试</Button>}/>}
        {loading && !report && <div className="analytics-loading"><Spin/></div>}
        {report && <>
            <dl className="analytics-totals">
                <div><dt>历史累计访问次数</dt><dd>{number.format(report.site.lifetime)}</dd></div>
                <div><dt>近七天访问量</dt><dd>{number.format(report.site.week)}</dd></div>
                <div><dt>今日访问量</dt><dd>{number.format(report.site.today)}</dd></div>
            </dl>
            <div className="analytics-charts">
                <DailyTraffic days={report.days}/>
                <ArticleRanking articles={report.articles}/>
            </div>
            <TrafficTable title="文章访问明细" name="文章标题" activity="访问" rows={report.articles}/>
            {report.musicActive
                ? <TrafficTable title="音乐播放明细" name="音乐标题" activity="播放" rows={report.music}/>
                : <section className="analytics-panel"><h2>音乐播放明细</h2><Alert message="音乐统计暂不可用" type="warning" showIcon/></section>}
        </>}
    </div>;
}
