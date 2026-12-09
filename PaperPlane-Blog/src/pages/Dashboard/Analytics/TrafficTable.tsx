import {Table} from 'antd';
import type {AnalyticsReport} from './useAnalyticsReport';

type Row = AnalyticsReport['articles'][number];
const number = new Intl.NumberFormat('zh-CN');

export function TrafficTable({title, name, activity, rows}: {title: string; name: string; activity: string; rows: Row[]}) {
    return <section className="analytics-panel">
        <h2>{title}</h2>
        <Table<Row> rowKey="id" dataSource={rows} size="middle"
            pagination={{defaultPageSize: 15, showSizeChanger: true, pageSizeOptions: [15, 30, 60], hideOnSinglePage: true}}
            scroll={{x: 550}} locale={{emptyText: '暂无数据'}}
            columns={[
                {title: name, dataIndex: 'title', key: 'title', ellipsis: true},
                {title: '历史累计', dataIndex: 'lifetime', key: 'lifetime', align: 'right', width: 124, sorter: (a,b) => a.lifetime - b.lifetime, render: value => number.format(value)},
                {title: `7 天${activity}`, dataIndex: 'week', key: 'week', align: 'right', width: 124, sorter: (a,b) => a.week - b.week, render: value => number.format(value)},
                {title: `今日${activity}量`, dataIndex: 'today', key: 'today', align: 'right', width: 124, sorter: (a,b) => a.today - b.today, render: value => number.format(value)},
            ]}/>
    </section>;
}
