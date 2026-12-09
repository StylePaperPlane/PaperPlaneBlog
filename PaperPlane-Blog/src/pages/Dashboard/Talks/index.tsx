import './index.sass'
import {Pagination} from 'antd';
import {Avatar, Button, Card, Col, Form, Input, message, Modal, Popconfirm, Row} from "antd";
import {EditOutlined, DeleteOutlined, PlusOutlined} from '@ant-design/icons';
import DashboardToolbar from '../ui/DashboardToolbar';
import {useEffect, useState} from "react";
import {Talk, updateTalk} from "../../../interface/TalkType";
import {useSelector} from "react-redux";
import UserState from "../../../interface/UserState";
import {createTalk, delTalkById, getTalkList, updateTalkById} from "../../../apis/TalkMethods.tsx";

const Comments = () => {
    //hooks区域
    //修改弹出窗口
    const [form] = Form.useForm();
    const [open, setOpen] = useState(false);
    const [confirmLoading, setConfirmLoading] = useState(false);
    const [talks,setTalks] = useState<Talk[]>([])
    const [page,setPage] = useState(1);
    const [total,setTotal] = useState(0);
    const [revision,setRevision] = useState(0);
    const [isEdit,setEdit] = useState(0)
    const avatar = useSelector((state: { user: UserState }) => state.user.avatar);


    const initTalkList = async () => {setRevision(value => value + 1);};
    useEffect(() => {
        const controller = new AbortController();
        getTalkList({page, pageSize: 8}, controller.signal).then(res => {
            if (controller.signal.aborted) return;
            const last = Math.max(1, Math.ceil(res.data.total / 8));
            if (page > last) {setPage(last);return;}
            setTotal(res.data.total);setTalks(res.data.data);
        }).catch(() => {if (!controller.signal.aborted) message.error('获取说说失败');});
        return () => controller.abort();
    }, [page, revision]);

    const showModal = () => {
        setOpen(true);
    };

    const change_comment = (value: Talk) => {
        setEdit(value.talkKey)
        showModal()
        form.setFieldsValue({
            talkTitle: value.talkTitle,
            content: value.content,
        });
    }

    const handleOk = async () => {
        if (isEdit !== 0) {
            const data: updateTalk = {
                talkTitle: form.getFieldsValue().talkTitle,
                content: form.getFieldsValue().content
            }
            // 更新
            updateTalkById(data,isEdit).then(async (res: { status: number; }) => {
                if (res.status == 200) {
                    initTalkList().then(() => {
                        message.success("更新成功")
                        setEdit(0);
                        form.resetFields();
                        setOpen(false);
                    })
                } else {
                    await message.error("更新失败")
                    setEdit(0);
                    form.resetFields();
                    setOpen(false);
                }
            })
        } else {
            form.validateFields().then(() => {
                setConfirmLoading(true);
                onFinish();
                message.success('发布成功');
                setConfirmLoading(false);
                form.resetFields();
                setOpen(false);
            });
        }
    };

    const handleCancel = () => {
        setEdit(0)
        form.resetFields()
        setOpen(false);
    };

    //确认逻辑
    const confirm = async (id: number) => {
        try {
            const res = await delTalkById(id);
            if (res.status === 200) {
                await initTalkList();
                message.success("删除成功");
            } else {
                await message.error("删除失败");
            }
        } catch {
            await message.error("删除失败");
        }
    }

    //表单提交
    const onFinish = async () => {
        const formValues = form.getFieldsValue();
        const data: updateTalk = {talkTitle:formValues.talkTitle, content:formValues.content}
        const res = await createTalk(data)
        if(res.status === 200){
            await initTalkList();
        }
    };

    //弹窗表单
    const formItemLayout = {
        labelCol: {
            xs: { span: 24 },
            sm: { span: 6 },
        },
        wrapperCol: {
            xs: { span: 24 },
            sm: { span: 14 },
        },
    };



    return <div className='Comments_Body allin'>
            <DashboardToolbar title="说说" actions={<Button type="primary" icon={<PlusOutlined/>} onClick={showModal}>添加</Button>}/>
            <Row gutter={16} style={{ display: 'grid',
                gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))",
                gridGap: 30 }}>
                {talks.map((talk:Talk) => (
                    <Col key={talk.talkKey}>
                        <Card
                            hoverable
                            style={{ width: 300, marginTop: 25 ,fontWeight:600}}
                            className='talkCard'
                            actions={[
                                <Button key="edit" type="text" icon={<EditOutlined/>} onClick={()=>change_comment(talk)}>编辑</Button>,
                                <Popconfirm
                                    title="删除确认"
                                    description="确定删除此说说?"
                                    onConfirm={()=>confirm(talk.talkKey)}
                                    okText="删除"
                                    cancelText="取消"
                                    key="delete"
                                >
                                    <Button type="text" danger icon={<DeleteOutlined/>}>删除</Button>
                                </Popconfirm>
                            ]}
                        >
                            <Card.Meta
                                avatar={<Avatar src={avatar} />}
                                title={talk.talkTitle}
                                description={talk.content}
                            />
                        </Card>
                    </Col>
                ))}
            </Row>
            <Pagination current={page} total={total} pageSize={8} showSizeChanger={false} onChange={setPage} style={{marginTop: 24}}/>

            <Modal
                title="说说修改"
                open={open}
                onOk={handleOk}
                confirmLoading={confirmLoading}
                onCancel={handleCancel}
                okText={isEdit===0? '发布' : '保存'}
                cancelText='取消'
            >
                <Form {...formItemLayout} variant="filled" style={{ maxWidth: 600 }} onFinish={onFinish} form={form}>
                    <Form.Item<string> label="标题" name="talkTitle">
                        <Input />
                    </Form.Item>

                    <Form.Item<string>
                        label="内容"
                        name="content"
                    >
                        <Input.TextArea autoSize/>
                    </Form.Item>

                </Form>
            </Modal>
    </div>
}

export default Comments
