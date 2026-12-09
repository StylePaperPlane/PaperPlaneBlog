import type {AccessChallenge, VerifyAccessRequest, VerifiedAccess} from '../blog-api/types';
import {blogRoutes} from '../blog-api/routes';
import {useEffect, useRef, useState, useSyncExternalStore} from 'react';
import {Alert, Button, Modal} from 'antd';
import {httpBaseURL} from '../../apis/axios';
import {loadLoginTurnstile} from '../login-security/lib/turnstileLoader';
import {cancelAccessVerification, completeAccessVerification, getAccessState, subscribeAccess} from './controller';

async function accessRequest<K extends 'challengeAccess' | 'verifyAccess'>(operation: K, body: K extends 'verifyAccess' ? VerifyAccessRequest : Record<string, never>): Promise<K extends 'verifyAccess' ? VerifiedAccess : AccessChallenge> {
    const response = await fetch(`${httpBaseURL}${blogRoutes[operation].path}`, {
        method: 'POST', headers: {'Content-Type': 'application/json'}, credentials: 'include',
        body: JSON.stringify(body), signal: AbortSignal.timeout(12_000),
    });
    const result = await response.json();
    if (!response.ok) {
        if (response.status === 429) throw new Error(`请求较频繁，请等待 ${result.retryAfter || 5} 秒后重试`);
        if (response.status === 503) throw new Error('验证服务暂时不可用，请稍后重试');
        throw new Error('验证未通过或已过期，请重试验证');
    }
    return result.data;
}
function Challenge() {
    const mount = useRef<HTMLDivElement>(null);
    const [attempt, setAttempt] = useState(0);
    const [message, setMessage] = useState('正在加载阅读验证…');
    const [busy, setBusy] = useState(false);
    useEffect(() => {
        let disposed = false;
        let widget = '';
        let submitting = false;
        setMessage('正在加载阅读验证…');
        const sitekey = import.meta.env.VITE_LOGIN_TURNSTILE_SITE_KEY?.trim();
        if (!sitekey) {setMessage('阅读验证尚未配置，请联系站点管理员'); return;}
        void Promise.all([
            loadLoginTurnstile(), accessRequest('challengeAccess', {}),
        ]).then(([api, challenge]) => {
            if (disposed || !mount.current) return;
            setMessage('请完成验证后继续阅读');
            widget = api.render(mount.current, {
                sitekey, action: 'site_access', cData: challenge.challengeId,
                theme: 'auto', appearance: 'always', size: 'flexible',
                callback: token => {
                    if (disposed || submitting) return;
                    submitting = true; setBusy(true); setMessage('正在确认验证结果…');
                    void accessRequest('verifyAccess', {challengeId: challenge.challengeId, token})
                        .then(() => {if (!disposed) completeAccessVerification();})
                        .catch(error => {if (!disposed) setMessage(error instanceof Error ? error.message : '验证失败，请重试');})
                        .finally(() => {submitting = false; if (!disposed) setBusy(false);});
                },
                'expired-callback': () => {if (!disposed) setMessage('验证已过期，请重试验证');},
                'error-callback': () => {if (!disposed) setMessage('验证加载失败，请检查网络并重试');},
                'unsupported-callback': () => {if (!disposed) setMessage('当前浏览器不支持安全验证');},
            });
        }).catch(error => {if (!disposed) setMessage(error instanceof Error ? error.message : '验证加载失败');});
        return () => {disposed = true; if (widget) window.turnstile?.remove(widget);};
    }, [attempt]);
    return <>
        <p>访问速度触发了站点保护，完成验证后会继续刚才的读取。</p>
        <div ref={mount} />
        <p role="status" aria-live="polite">{message}</p>
        <Button disabled={busy} onClick={() => setAttempt(value => value + 1)}>重新验证</Button>
    </>;
}
export function SiteAccessGate() {
    const state = useSyncExternalStore(subscribeAccess, getAccessState);
    const [now, setNow] = useState(Date.now());
    useEffect(() => {
        if (!state || state.kind === 'challenge') return;
        setNow(Date.now());
        const timer = setInterval(() => setNow(Date.now()), 1000);
        return () => clearInterval(timer);
    }, [state]);
    if (!state) return null;
    const remaining = Math.max(0, Math.ceil((state.retryAt - now) / 1000));
    return <Modal open title="阅读访问保护" maskClosable={false} onCancel={cancelAccessVerification} footer={null} width={440}>
        {state.kind === 'challenge' ? <Challenge /> : <>
            <Alert type="warning" showIcon message={state.kind === 'unavailable' ? '访问保护暂时不可用，请稍后重试' : '访问频率较高，请稍后继续'} />
            <p role="status">{remaining ? `请等待 ${remaining} 秒` : '现在可以重试读取'}</p>
            <Button disabled={remaining > 0} onClick={() => window.location.reload()}>重新读取</Button>
        </>}
    </Modal>;
}
