import {webcrypto,createHash} from 'node:crypto';
import {execFileSync} from 'node:child_process';
import {writeFile} from 'node:fs/promises';
const url = new URL(process.argv[2] ?? 'http://localhost:4173');
if (!['localhost','127.0.0.1','[::1]'].includes(url.hostname)) throw new Error('Load tests are restricted to isolated loopback services');
const count = Number(process.argv.find(v=>v.startsWith('--sessions='))?.split('=')[1] ?? 100);
if (!Number.isInteger(count) || count < 1 || count > 100) throw new Error('sessions must be 1..100');
const out = process.argv.find(v=>v.startsWith('--out='))?.slice(6) ?? 'media-load-report.json';
const admit=process.argv.includes('--admit-fixtures');
if(admit && !process.env.CHECK_ADMIN_TOKEN) throw new Error('Fixture admission requires CHECK_ADMIN_TOKEN for the isolated stub');
const container=process.argv.find(v=>v.startsWith('--server-container='))?.split('=')[1];
if(container && !/^paperplane-[a-z0-9-]+$/.test(container)) throw new Error('Invalid isolated container name');
const memorySamples=[];
function memory() {if(container) {try {memorySamples.push({at:new Date().toISOString(),stats:JSON.parse(execFileSync('docker',['stats','--no-stream','--format','{{json .}}',container],{encoding:'utf8'}))});}catch{}}}
const events = [], reasons = {};
const started = new Date().toISOString();
const catalog = await (await fetch(new URL('/v2/catalog',url))).json();
const assetId = catalog.data.tracks[0]?.assetId;
if (!assetId) throw new Error('Seed an isolated playable track first');
const devices = await Promise.all(Array.from({length:count},async () => {
    const pair=await webcrypto.subtle.generateKey({name:'RSA-OAEP',modulusLength:2048,publicExponent:new Uint8Array([1,0,1]),hash:'SHA-256'},false,['encrypt','decrypt']);
    return webcrypto.subtle.exportKey('jwk',pair.publicKey);
}));
async function request(path,body,cookie) {
    const before=performance.now();
    const result=await fetch(new URL(path,url),{method:'POST',headers:{'content-type':'application/json','x-media-fingerprint':'00'.repeat(32),...(cookie?{cookie}:{})},body:JSON.stringify(body),signal:AbortSignal.timeout(30_000)});
    const payload=await result.json();
    const decision=payload.decision ?? payload.data?.decision;
    const reason=decision?.action && decision.action!=='allow' ? decision.reason : result.ok?'allowed':payload.detail ?? `http_${result.status}`;
    reasons[reason]=(reasons[reason]??0)+1;
    events.push({phase:path.endsWith('/keys')?'keys':path.endsWith('/leases')?'lease':'session',status:result.status,latencyMs:performance.now()-before,reason});
    return {payload,cookie:result.headers.get('set-cookie')?.split(';')[0],ok:result.ok && (!decision || decision.action==='allow')};
}
memory();
await Promise.all(devices.map(async jwk => {
    try {
        const session=await request('/v2/playback/sessions',{fingerprintSha256:'00'.repeat(32),fingerprintVersion:1,devicePublicKey:{kty:'RSA',alg:'RSA-OAEP-256',e:jwk.e,n:jwk.n}});
        if(admit && session.cookie) {
            // Explicit test-fixture admission exercises 100 authorized actors
            // without weakening production IP diversity or faking Turnstile.
            const device=createHash('sha256').update(JSON.stringify({e:jwk.e,kty:'RSA',n:jwk.n})).digest('hex');
            const result=await fetch(new URL(`/v2/admin/risk/devices/${device}`,url),{method:'PATCH',headers:{authorization:process.env.CHECK_ADMIN_TOKEN,'content-type':'application/json'},body:JSON.stringify({blocked:false})});
            if(!result.ok) throw new Error('Fixture admission failed');
        } else if(!session.ok) return;
        const lease=await request('/v2/playback/leases',{assetId},session.cookie);
        if(lease.ok) await request(`/v2/playback/leases/${lease.payload.data.leaseId}/keys`,{start:0,count:1},session.cookie);
    } catch {reasons.network_error=(reasons.network_error??0)+1;}
}));
memory();
const latency={};
for(const phase of ['session','lease','keys']) {const values=events.filter(e=>e.phase===phase).map(e=>e.latencyMs).sort((a,b)=>a-b);latency[phase]={requests:values.length,p50:values[Math.floor(values.length*.5)]??null,p95:values[Math.floor(values.length*.95)]??null,p99:values[Math.floor(values.length*.99)]??null};}
const report={started,finished:new Date().toISOString(),node:process.version,platform:`${process.platform}/${process.arch}`,sessions:count,admission:admit?'isolated administrator fixture admission':'default risk rules',latency,reasons,clientRssBytes:process.memoryUsage().rss,serverMemory:memorySamples.length?memorySamples:process.env.CHECK_SERVER_MEMORY ?? 'record docker stats alongside this report',events};
await writeFile(out,JSON.stringify(report,null,2)+'\n');
console.log(JSON.stringify({sessions:count,latency,reasons,report:out}));
