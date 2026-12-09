import './index.sass';
import {Button, Image, Popconfirm, Space, Switch, Table, message} from 'antd';
import type {TableProps} from 'antd';
import {PlusOutlined} from '@ant-design/icons';
import {useEffect, useMemo, useState} from 'react';
import type {PlayerPlaylistId} from '../../../features/music-player/model/playlist';
import type {MusicTrack} from '../../../interface/MusicType';
import {resolveMusicUrl} from '../../../utils/musicUrl';
import MusicEditModal from './components/MusicEditModal';
import MusicUploadModal from './components/MusicUploadModal';
import PlaylistEditor from './components/PlaylistEditor';
import PlaylistRail from './components/PlaylistRail';
import {mediaClient} from '../../../features/secure-media/api/client';
import getToken from '../../../apis/getToken';
import {MusicRiskPanel} from './components/MusicRiskPanel';
import {useMusicAdmin} from './hooks/useMusicAdmin';
import {usePlaylistAdmin} from './hooks/usePlaylistAdmin';

const Music = () => {
    const [selectedPlaylistId, setSelectedPlaylistId] = useState<PlayerPlaylistId>('all');
    const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([]);
    const [uploadOpen, setUploadOpen] = useState(false);
    const [riskOpen, setRiskOpen] = useState(false);
    const [editingTrack, setEditingTrack] = useState<MusicTrack | null>(null);
    const [saving, setSaving] = useState(false);
    const admin = useMusicAdmin();
    const playlistAdmin = usePlaylistAdmin();
    const selectedPlaylist = typeof selectedPlaylistId === 'number'
        ? playlistAdmin.playlists.find(item => item.playlistId === selectedPlaylistId)
        : undefined;

    useEffect(() => {
        if (typeof selectedPlaylistId === 'number' && !selectedPlaylist) setSelectedPlaylistId('all');
    }, [selectedPlaylist, selectedPlaylistId]);

    const deleteSelected = async () => {
        if (!selectedRowKeys.length) {
            message.warning('请先选择歌曲');
            return;
        }
        await admin.deleteTracks(selectedRowKeys as number[]);
        await playlistAdmin.refresh();
        setSelectedRowKeys([]);
    };

    const saveEdit = async (values: Partial<MusicTrack>) => {
        if (!editingTrack) return;
        setSaving(true);
        try {
            await admin.saveTrack(editingTrack, values);
            setEditingTrack(null);
        } finally {
            setSaving(false);
        }
    };

    const columns = useMemo<TableProps<MusicTrack>['columns']>(() => [
        {
            title: '封面', dataIndex: 'coverUrl', width: 72,
            render: coverUrl => <Image src={resolveMusicUrl(coverUrl)} width={52} height={52} style={{objectFit: 'cover', borderRadius: 4}} />,
        },
        {
            title: '歌曲', dataIndex: 'title',
            render: (_, track) => (
                <div className="music-admin-title"><strong>{track.title}</strong><span>{track.artist || '未知歌手'}</span></div>
            ),
        },
        {title: '格式', dataIndex: 'audioFormat', width: 80, responsive: ['sm'], render: format => <span className="music-admin-format">{String(format).toUpperCase()}</span>},
        {title: '排序', dataIndex: 'sortOrder', width: 90, responsive: ['sm']},
        {
            title: '启用', dataIndex: 'enabled', width: 72,
            render: (_, track) => <Switch checked={track.enabled} onChange={checked => void admin.setTrackEnabled(track, checked)} aria-label={`${track.title} 启用状态`} />,
        },
        {title: '操作', width: 170, render: (_, track) => <Space><Button type="link" onClick={() => setEditingTrack(track)}>编辑</Button><Popconfirm title="重新加密此曲目？" description="所有旧租约将撤销；旧版本缓存需按运维手册清除。" onConfirm={async () => {
            const result = await mediaClient.POST('/v2/admin/tracks/{id}/rekey', {params: {path: {id: track.musicKey}}, headers: {Authorization: `Bearer ${getToken() ?? ''}`}});
            if (!result.data) {message.error('重新加密失败，请稍后重试'); return;}
            message.success('已生成新密钥和密文，旧租约已撤销'); await admin.refresh();
        }}><Button danger type="link">重新加密</Button></Popconfirm></Space>},
    ], [admin]);

    return (
        <div className="music-admin allin">
            <div className="music-admin-actions">
                <Button onClick={() => setRiskOpen(true)}>音乐风控与会话</Button>
            </div>
            <MusicRiskPanel open={riskOpen} onClose={() => setRiskOpen(false)} />
            <div className="music-admin-layout">
                <PlaylistRail
                    playlists={playlistAdmin.playlists}
                    selectedId={selectedPlaylistId}
                    allTrackCount={admin.tracks.length}
                    loading={playlistAdmin.loading}
                    onSelect={setSelectedPlaylistId}
                    onCreate={async name => {
                        const created = await playlistAdmin.add(name);
                        setSelectedPlaylistId(created.playlistId);
                    }}
                />
                <main className="music-admin-content">
                    {selectedPlaylist ? (
                        <PlaylistEditor
                            playlist={selectedPlaylist}
                            tracks={admin.tracks}
                            saving={playlistAdmin.savingId === selectedPlaylist.playlistId}
                            onRename={name => playlistAdmin.rename(selectedPlaylist.playlistId, name)}
                            onDelete={async () => {
                                await playlistAdmin.remove(selectedPlaylist.playlistId);
                                setSelectedPlaylistId('all');
                            }}
                            onTrackIdsChange={trackIds => playlistAdmin.replaceTracks(selectedPlaylist.playlistId, trackIds)}
                        />
                    ) : (
                        <>
                            <div className="music-admin-toolbar">
                                <div><h2>音乐管理</h2><p>共 {admin.tracks.length} 首歌曲，已选 {selectedRowKeys.length} 首</p></div>
                                <Space>
                                    <Button danger disabled={!selectedRowKeys.length} onClick={() => void deleteSelected()}>删除</Button>
                                    <Button type="primary" icon={<PlusOutlined />} onClick={() => setUploadOpen(true)}>上传音乐</Button>
                                </Space>
                            </div>
                            <Table
                                rowKey="musicKey"
                                columns={columns}
                                dataSource={admin.tracks}
                                loading={admin.loading}
                                tableLayout="fixed"
                                scroll={{x: 480}}
                                pagination={{pageSize: 8, showSizeChanger: false}}
                                rowSelection={{selectedRowKeys, onChange: setSelectedRowKeys}}
                            />
                        </>
                    )}
                </main>
            </div>

            <MusicUploadModal open={uploadOpen} uploading={admin.uploading} progress={admin.uploadProgress} onClose={() => setUploadOpen(false)} onUpload={admin.uploadTrack} />
            <MusicEditModal track={editingTrack} saving={saving} onClose={() => setEditingTrack(null)} onSave={saveEdit} />
        </div>
    );
};

export default Music;
