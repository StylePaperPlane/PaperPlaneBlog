import {useEffect, useRef, useState} from 'react';
import {Modal} from 'antd';
import {loadLoginTurnstile} from '../../login-security/lib/turnstileLoader';
export function PlaybackChallenge({id, onDone}: {id: string; onDone: (token?: string) => void}) {
    const mount = useRef<HTMLDivElement>(null);
    const done = useRef(onDone); done.current = onDone;
    const [status, setStatus] = useState('检测到异常播放请求，请完成验证后继续。');
    useEffect(() => {
        let disposed = false; let widget = '';
        const sitekey = import.meta.env.VITE_MEDIA_TURNSTILE_SITE_KEY?.trim();
        if (!sitekey) {setStatus('播放验证尚未配置，请联系管理员。'); return;}
        void loadLoginTurnstile().then(api => {
            if (disposed || !mount.current) return;
            widget = api.render(mount.current, {
                sitekey, action: 'media_playback', cData: id, theme: 'auto', appearance: 'always', size: 'flexible',
                callback: token => done.current(token),
                'expired-callback': () => setStatus('验证已过期，请重新完成。'),
                'error-callback': () => setStatus('验证服务暂时不可用，请稍后重试。'),
                'unsupported-callback': () => setStatus('当前浏览器不支持验证。'),
            });
        }).catch(() => setStatus('验证组件加载失败，请检查网络后重试。'));
        return () => {disposed = true; if (widget) window.turnstile?.remove(widget);};
    }, [id]);
    return <Modal open title="播放安全验证" footer={null} onCancel={() => onDone()} maskClosable={false}><p role="status">{status}</p><div ref={mount} /></Modal>;
}
