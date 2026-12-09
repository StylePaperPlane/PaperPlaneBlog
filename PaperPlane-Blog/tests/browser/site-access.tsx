import {useState} from 'react';
import {createRoot} from 'react-dom/client';
import http from '../../src/apis/axios';
import {SiteAccessGate} from '../../src/features/site-access/SiteAccessGate';

export function Fixture() {
    const [status, setStatus] = useState('等待读取');
    async function read() {
        setStatus('读取中');
        try {await Promise.all([http.get('/api/v2/notes/1'), http.get('/api/v2/categories')]); setStatus('读取完成');}
        catch {setStatus('读取受限');}
    }
    return <><SiteAccessGate /><button onClick={() => void read()}>读取文章</button><output data-testid="read-status">{status}</output></>;
}
createRoot(document.getElementById('root')!).render(<Fixture />);
