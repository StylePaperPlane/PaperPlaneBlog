import {useCallback, useEffect, useState} from 'react';
import {Alert, Button, Drawer, Space, Table, Tabs, Tag, message} from 'antd';
import {mediaClient} from '../../../../features/secure-media/api/client';
import type {components} from '../../../../features/secure-media/api/schema';
import getToken from '../../../../apis/getToken';
type Snapshot = components['schemas']['RiskSnapshot'];
const adminHeaders = () => ({Authorization: `Bearer ${getToken() ?? ''}`});
export function MusicRiskPanel({open, onClose}: {open: boolean; onClose: () => void}) {
    const [snapshot, setSnapshot] = useState<Snapshot>();
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState('');
    const refresh = useCallback(async () => {
        setLoading(true); setError('');
        try {
            const result = await mediaClient.GET('/v2/admin/risk', {headers: adminHeaders()});
            if (!result.data) throw new Error('无法读取音乐风控状态');
            setSnapshot(result.data.data);
        } catch {setError('无法读取风控状态，请检查管理员会话或网络后重试。');} finally {setLoading(false);}
    }, []);
    useEffect(() => {if (open) void refresh();}, [open, refresh]);
    const setBlock = async (device: string, blocked: boolean) => {
        const result = await mediaClient.PATCH('/v2/admin/risk/devices/{device}', {params: {path: {device}}, body: {blocked}, headers: adminHeaders()});
        if (!result.data) {message.error('操作失败，请重试'); return;}
        message.success(blocked ? '已限制设备，活动播放将在 30 秒内停止' : '已解除限制，音频预算保持不变');
        await refresh();
    };
    const revoke = async (id: string) => {
        const result = await mediaClient.POST('/v2/admin/risk/sessions/{id}/revoke', {params: {path: {id}}, headers: adminHeaders()});
        if (!result.data) {message.error('撤销失败，请重试'); return;}
        message.success('播放会话已撤销'); await refresh();
    };
    return <Drawer title="音乐风控" open={open} onClose={onClose} width="min(100vw, 1100px)" extra={<Button loading={loading} onClick={() => void refresh()}>刷新</Button>}>
        {error && <Alert type="error" message={error} showIcon />}
        <p>显示最近 200 条记录。设备标识为公钥摘要；原始 IP、指纹和密钥不进入审计列表。</p>
        <Tabs items={[
            {key: 'events', label: '风险事件', children: <Table rowKey="eventId" size="small" loading={loading} dataSource={snapshot?.events} scroll={{x: 760}} columns={[
                {title: '时间', dataIndex: 'createdAt', render: value => new Date(value).toLocaleString()},
                {title: '原因码', dataIndex: 'reason'},
                {title: '决定', dataIndex: 'action'},
                {title: '设备', dataIndex: 'device', ellipsis: true},
                {title: '处置', render: (_, row) => <Button danger onClick={() => void setBlock(row.device, true).catch(() => message.error('网络异常，请重试'))}>限制设备</Button>},
            ]} />},
            {key: 'devices', label: '当前限制', children: <Table rowKey="device" size="small" dataSource={snapshot?.devices} scroll={{x: 760}} columns={[
                {title: '设备', dataIndex: 'device', ellipsis: true},
                {title: '状态', render: (_, row) => <Tag color="orange">{row.blocked ? '封禁' : '冷却'}</Tag>},
                {title: '原因码', dataIndex: 'reason'},
                {title: '恢复时间', render: (_, row) => row.blocked ? '需管理员解除' : new Date(row.cooldownUntil).toLocaleString()},
                {title: '处置', render: (_, row) => <Button onClick={() => void setBlock(row.device, false).catch(() => message.error('网络异常，请重试'))}>解除限制</Button>},
            ]} />},
            {key: 'sessions', label: '播放会话', children: <Table rowKey="sessionId" size="small" dataSource={snapshot?.sessions} scroll={{x: 760}} columns={[
                {title: '会话', dataIndex: 'sessionId', ellipsis: true},
                {title: '设备', dataIndex: 'device', ellipsis: true},
                {title: '到期', dataIndex: 'expiresAt', render: value => new Date(value).toLocaleString()},
                {title: '状态', render: (_, row) => <Space>{row.revoked ? <Tag>已撤销</Tag> : new Date(row.expiresAt).getTime() <= Date.now() ? <Tag>已过期</Tag> : <><Tag color="green">有效</Tag><Button danger onClick={() => void revoke(row.sessionId).catch(() => message.error('网络异常，请重试'))}>撤销</Button></>}</Space>},
            ]} />},
        ]} />
    </Drawer>;
}
