// Execute the actual production blog locations in a loopback-only disposable
// Nginx. Only TLS/origin checks and upstream addresses are replaced for isolation.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {mkdtemp, readFile, writeFile, mkdir, rm, realpath} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {resolve, sep} from 'node:path';
import {fileURLToPath} from 'node:url';
import {setTimeout as delay} from 'node:timers/promises';
const root=fileURLToPath(new URL('../',import.meta.url));
const source=await readFile(resolve(root,'PaperPlane-Blog/nginx.production.conf'),'utf8');
const marker=source.indexOf('  server_name blog.paperplane.codes;');
assert(marker>0);
const start=source.lastIndexOf('server {',marker),end=source.indexOf('\nserver {',marker);
let blog=source.slice(start,end<0?undefined:end);
blog=blog.replace('listen 443 ssl;','listen 80;').replace('http2 on;','')
    .replace(/^\s*ssl_.*;\r?$/gm,'')
    .replace('if ($paperplane_cloudflare_peer = 0) { return 444; }','')
    .replaceAll('http://paperplane_go','http://127.0.0.1:8080');
const head=source.slice(0,source.indexOf('\n# Fixed private')).replace('include /etc/nginx/cloudflare-realip.conf;','');
const temp=await mkdtemp(resolve(tmpdir(),'paperplane-reader-edge-'));
const name=`paperplane-reader-edge-${process.pid}`;
function docker(args){const r=spawnSync('docker',args,{encoding:'utf8'});if(r.status!==0)throw Error(r.stderr);return r.stdout.trim();}
let started=false;
try{
    await mkdir(resolve(temp,'html/assets'),{recursive:true});
    await mkdir(resolve(temp,'html/vendor'));
    await writeFile(resolve(temp,'html/index.html'),'isolated page');
    await writeFile(resolve(temp,'html/assets/test.js'),'export const test=true;');
    await writeFile(resolve(temp,'html/vendor/route-abcdefgh.js'),'export const route=true;');
    await writeFile(resolve(temp,'nginx.conf'),`${head}\n${blog}\nserver {listen 8080; location / {default_type application/json; return 200 '{"fixture":true}';}}\n`);
    docker(['run','-d','--name',name,'-p','127.0.0.1::80','-v',`${temp}/nginx.conf:/etc/nginx/conf.d/default.conf:ro`,'-v',`${temp}/html:/usr/share/nginx/html:ro`,'nginx:1.30.6-alpine']);started=true;
    const inspect=JSON.parse(docker(['inspect',name]))[0];
    const port=inspect.NetworkSettings.Ports['80/tcp'][0].HostPort;
    const origin=`http://127.0.0.1:${port}`;
    const request=async path=>{const response=await fetch(origin+path,{headers:{Host:'blog.paperplane.codes'},signal:AbortSignal.timeout(5000)});const body=await response.text();return {status:response.status,body,retry:response.headers.get('retry-after'),cache:response.headers.get('cache-control'),type:response.headers.get('content-type')};};
    let ready=false;for(let i=0;i<30;i++){try{if((await request('/')).status===200){ready=true;break;}}catch{}await delay(100);}assert(ready,'Nginx fixture did not start');
    assert.match((await request('/read/article')).cache ?? '',/no-cache/,'SPA HTML must revalidate');
    const pages=[];for(let i=0;i<40;i++)pages.push(await request(`/read/${i}`));
    assert(pages.some(v=>v.status===200)&&pages.some(v=>v.status===429),'HTML burst was not limited');
    const staticResponse=await request('/assets/test.js');assert.equal(staticResponse.status,200,'HTML exhaustion affected static budget');
    const chunks=await Promise.all(Array.from({length:30},()=>request('/vendor/route-abcdefgh.js')));
    assert(chunks.every(chunk=>chunk.status===200 && /javascript/.test(chunk.type) && /max-age=31536000/.test(chunk.cache)),'Route chunks must load during an HTML burst');
    const missing=await request('/vendor/missing-abcdefgh.js');
    assert.equal(missing.status,404,'Missing JavaScript must not return SPA HTML');
    assert.doesNotMatch(missing.cache ?? '',/max-age=31536000/,'Missing JavaScript should not be cached as a versioned asset');
    const apis=[];for(let i=0;i<170;i++)apis.push(await request('/api/v2/notes'));
    const limited=apis.find(v=>v.status===429);assert(limited,'API burst was not limited');
    assert.equal(JSON.parse(limited.body).reason,'reader_edge_rate_limited');assert.equal(limited.retry,'5');
    assert.equal((await request('/api/internal/auth/introspect')).status,404);
    assert.equal((await request('/api/internal/metrics')).status,404);
    console.log(JSON.stringify({html:counts(pages),api:counts(apis),staticStatus:staticResponse.status,reason:JSON.parse(limited.body).reason}));
}finally{
    if(started)docker(['rm','-f',name]);
    const target=await realpath(temp),parent=await realpath(tmpdir());
    assert(target.startsWith(parent+sep)&&target.includes('paperplane-reader-edge-'));
    await rm(target,{recursive:true,force:true});
}
function counts(results){return results.reduce((out,v)=>({...out,[v.status]:(out[v.status]||0)+1}),{});}
