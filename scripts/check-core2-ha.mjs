// Disposable, loopback-only real Sentinel + two-release-container fault test.
// Never accepts a server URL, production compose or existing data volume.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {randomBytes} from 'node:crypto';
import {mkdtemp,writeFile,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {setTimeout as delay} from 'node:timers/promises';
import {configureCore2Topology,renderGoUpstream,deploymentOptions} from './core2-topology.mjs';
const option=k=>process.argv.find(v=>v.startsWith(`--${k}=`))?.slice(k.length+3);
const selection=deploymentOptions({instances:Number(option('instances')??2),redisMode:option('redis-mode')??'sentinel'});
const smokeOnly=process.argv.includes('--smoke-only');
if(selection.redisMode==='standalone'&&!smokeOnly)throw Error('Standalone has no failover; select --smoke-only');
const root=fileURLToPath(new URL('../',import.meta.url));
const temp=await mkdtemp(resolve(tmpdir(),'paperplane-core2-ha-'));
const project=`paperplane-ha-${process.pid}`;
const file=resolve(temp,'compose.json');
const password=randomBytes(32).toString('base64');
const key=randomBytes(32).toString('base64');
const serviceToken=randomBytes(32).toString('base64');
const environment={...process.env,READER_REDIS_PASSWORD:password};
function run(args,inherit=false,allowFailure=false){const p=spawnSync('docker',args,{cwd:root,env:environment,encoding:'utf8',stdio:inherit?'inherit':'pipe'});if(p.status!==0&&!allowFailure)throw Error((p.stderr||'Docker fault test command failed').replaceAll(password,'[redacted]'));return p.stdout?.trim();}
const compose=(...args)=>run(['compose','-p',project,'-f',file,...args]);
async function until(fn,timeout=60000){const end=Date.now()+timeout;let last;while(Date.now()<end){try{const v=await fn();if(v)return v;}catch(e){last=e;}await delay(500);}throw last||Error('HA test readiness deadline');}
let started=false;
try {
    run(['build','--build-arg','COMMIT_SHA=local-ha-validation','-t','paperplane_core2:ha-check',resolve(root,'PaperPlane-Core2')],true);
    const upstream=renderGoUpstream(selection.instances);
    await writeFile(resolve(temp,'go-upstream.conf'),upstream);
    const nginx=upstream+`\nserver {listen 80;client_max_body_size 16m;access_log off;
 location / {proxy_pass http://paperplane_go;proxy_connect_timeout 1s;proxy_next_upstream error timeout;proxy_next_upstream_tries 2;proxy_set_header X-Real-IP 192.0.2.10;proxy_set_header Connection "";proxy_http_version 1.1;add_header X-Test-Node $upstream_addr always;}}
`;
    await writeFile(resolve(temp,'nginx.conf'),nginx);
    const c={networks:{paperplane_network:{},media_proxy:{internal:true,ipam:{config:[{subnet:'172.30.98.0/28'}]}}},volumes:{uploads:{}},services:{
        paperplane_db:{image:'postgres:16',environment:{POSTGRES_DB:'core2_check',POSTGRES_PASSWORD:'core2-isolated-only'},networks:{paperplane_network:{aliases:['core2-postgres']}},volumes:[{type:'bind',source:resolve(root,'PaperPlane-Core2/tests/integration/testdata/schema.sql'),target:'/docker-entrypoint-initdb.d/fixture.sql',read_only:true}],healthcheck:{test:['CMD','pg_isready','-U','postgres','-d','core2_check'],interval:'1s',timeout:'2s',retries:40}},
        paperplane_backend:{image:'paperplane_core2:ha-check',environment:{CORE_ENV:'production',CORE_BIND:'0.0.0.0:8080',CORE_DATABASE_URL:'postgres://postgres:core2-isolated-only@core2-postgres/core2_check?sslmode=disable',CORE_JWT_SECRET:key,CORE_CRAWL_SECRET:randomBytes(32).toString('base64'),CORE_UPLOAD_ROOT:'/data/uploads',CORE_STORAGE:'local',CORE_TRUSTED_PROXY_PEERS:'172.30.98.2',PAPERPLANE_INTERNAL_SERVICE_TOKEN:serviceToken,LOGIN_TURNSTILE_SECRET:'isolated-real-shaped-secret',LOGIN_TURNSTILE_HOSTNAME:'isolated.example'},networks:{paperplane_network:{aliases:['paperplane-core']}},volumes:[{type:'volume',source:'uploads',target:'/data/uploads'}],depends_on:{paperplane_db:{condition:'service_healthy'}}},
        paperplane_frontend:{image:'nginx:1.30.6-alpine',ports:['127.0.0.1::80'],networks:{paperplane_network:{},media_proxy:{ipv4_address:'172.30.98.2'}},volumes:[{type:'bind',source:resolve(temp,'nginx.conf'),target:'/etc/nginx/conf.d/default.conf',read_only:true}],depends_on:[]}
    }};
    configureCore2Topology(c,{scriptsDir:resolve(root,'PaperPlane-Core2/deploy'),upstreamConfig:resolve(temp,'go-upstream.conf'),...selection});
    // Compose-generated internal infrastructure has no published Redis port.
    for(const [name,s] of Object.entries(c.services))if(name.startsWith('paperplane_reader_'))assert(!s.ports);
    await writeFile(file,JSON.stringify(c),{mode:0o600});
    started=true;
    const infrastructure=Object.keys(c.services).filter(n=>n.startsWith('paperplane_reader_'));
    compose('up','-d','--wait','paperplane_db',...infrastructure);
    const preflight=spawnSync(process.execPath,['scripts/preflight-core2.mjs','--compose='+file,'--project='+project],{cwd:root,encoding:'utf8'});
    assert.equal(preflight.status,0,'Preflight rejected its own valid private topology');
    const conflict=spawnSync(process.execPath,['scripts/preflight-core2.mjs','--compose='+file,'--project=unrelated-preflight-test'],{cwd:root,encoding:'utf8'});
    assert.notEqual(conflict.status,0,'Preflight accepted networks owned by another deployment');
    console.log('PASS: deployment preflight accepts owned networks and rejects cross-project subnet conflicts.');
    compose('run','--rm','--no-deps','--entrypoint','/app/reader-state','paperplane_backend','--init');
    const goServices=selection.instances===2?['paperplane_backend','paperplane_backend_2']:['paperplane_backend'];
    compose('up','-d','--no-deps',...goServices,'paperplane_frontend');
    const frontend=compose('ps','-q','paperplane_frontend');
    const inspect=JSON.parse(run(['inspect',frontend]))[0];
    const port=inspect.NetworkSettings.Ports['80/tcp'][0].HostPort;
    const origin=`http://127.0.0.1:${port}`;
    const request=(path,headers={})=>fetch(origin+path,{headers,signal:AbortSignal.timeout(4000)});
    await until(async()=> (await request('/health')).status===200);
    // Run the cross-platform Go release smoke inside the edge's network stack.
    run(['run','--rm','--network','container:'+frontend,'-v',root+':/repo','-v','paperplane-core2-go-cache:/go','-w','/repo/PaperPlane-Core2','-e','CORE2_TEST_DATABASE_URL=postgres://postgres:core2-isolated-only@core2-postgres/core2_check?sslmode=disable','-e','CORE2_TEST_RELEASE_ORIGIN=http://127.0.0.1','-e','CORE2_TEST_RELEASE_KEY='+key,'-e','CORE2_TEST_RELEASE_SERVICE_TOKEN='+serviceToken,'golang:1.27.2-bookworm','go','test','-count=1','-v','-run','^TestReleaseContainer$','./tests/integration'],true);
    const first=await request('/api/v2/profile');assert.equal(first.status,200);
    const cookie=first.headers.get('set-cookie').split(';')[0];
    const seen=new Set(),status=[];
    for(let i=0;i<65;i++){const r=await request('/api/v2/profile',{Cookie:cookie});seen.add(r.headers.get('x-test-node'));status.push(r.status);await r.arrayBuffer();}
    assert.equal(seen.size,selection.instances);assert(status.includes(200)&&status.includes(429));
    console.log(`PASS: ${selection.instances} Go / ${selection.redisMode} shared state and uploaded files.`,JSON.stringify(Object.fromEntries([200,429].map(s=>[s,status.filter(x=>x===s).length]))));
    if(selection.instances===2){
    compose('stop','-t','1','paperplane_backend');
    for(let i=0;i<8;i++)assert.equal((await request('/health')).status,200);
    console.log('PASS: Nginx isolates a stopped Go instance.');
    compose('start','paperplane_backend');
    }
    const cli=(service,...args)=>compose('exec','-T',service,'sh','-c','REDISCLI_AUTH="$READER_REDIS_PASSWORD" exec redis-cli --raw "$@"','check',...args);
    const meta='paperplane:{reader}:meta';
    if(selection.redisMode==='standalone'){
        const before=cli('paperplane_reader_state','HGET',meta,'checkpoint');
        compose('restart','paperplane_reader_state');
        await until(async()=> (await request('/health')).status===200);
        assert.equal(cli('paperplane_reader_state','HGET',meta,'checkpoint'),before);
        console.log('PASS: original Redis AOF restart recovers by exact checkpoint, without a risk-window sleep.');
        if(selection.instances===2){
            // Resize this same Compose project, preserving every state/upload
            // volume. Unlike four fresh fixtures, this exercises a real change.
            for(const instances of [1,2]){
                const checkpoint=cli('paperplane_reader_state','HGET',meta,'checkpoint');
                configureCore2Topology(c,{scriptsDir:resolve(root,'PaperPlane-Core2/deploy'),upstreamConfig:resolve(temp,'go-upstream.conf'),instances,redisMode:'standalone'});
                await writeFile(file,JSON.stringify(c),{mode:0o600});
                await writeFile(resolve(temp,'go-upstream.conf'),renderGoUpstream(instances));
                await writeFile(resolve(temp,'nginx.conf'),renderGoUpstream(instances)+nginx.slice(upstream.length));
                compose('up','-d','--no-deps','--remove-orphans','paperplane_backend',...(instances===2?['paperplane_backend_2']:[]),'paperplane_frontend');
                compose('exec','-T','paperplane_frontend','nginx','-s','reload');
                await until(async()=> (await request('/health')).status===200);
                assert.equal(cli('paperplane_reader_state','HGET',meta,'checkpoint'),checkpoint);
            }
            console.log('PASS: same project resizes 2→1→2 Go with matching Nginx configuration and unchanged confirmed Redis checkpoint.');
        }
    }
    if(!smokeOnly){
        const sentinel='paperplane_reader_sentinel_1';
        const address=()=>cli(sentinel,'-p','26379','SENTINEL','get-master-addr-by-name','paperplane-reader').split(/\r?\n/)[0];
        const serviceFor=ip=>({'172.30.99.2':'paperplane_reader_state','172.30.99.3':'paperplane_reader_replica_1','172.30.99.4':'paperplane_reader_replica_2'})[ip];
        const nodes=['paperplane_reader_state','paperplane_reader_replica_1','paperplane_reader_replica_2'];
        const primary=serviceFor(address());
        // Ensure this scenario has a complete replica; another scenario below
        // deliberately promotes a replica which missed a confirmed mutation.
        const before=cli(primary,'HGET',meta,'checkpoint');
        await until(()=>nodes.every(n=>cli(n,'HGET',meta,'checkpoint')===before));
        const recordMap=n=>{const rows=cli(n,'HGETALL','paperplane:{reader}:records').split(/\r?\n/);return Object.fromEntries(Array.from({length:rows.length/2},(_,i)=>[rows[2*i],rows[2*i+1]]));};
        const records=recordMap(primary);
        const startedAt=Date.now();
        compose('kill','-s','SIGKILL',primary);
        await until(()=>serviceFor(address())!==primary);
        const promoted=serviceFor(address());
        await until(async()=> (await request('/health')).status===200);
        assert.equal(cli(promoted,'HGET',meta,'checkpoint'),before);
        assert.deepEqual(recordMap(promoted),records);
        console.log(`PASS: complete promoted replica automatically recovers in ${Date.now()-startedAt}ms; exact confirmed risk state retained.`);
        compose('start',primary);
        await until(()=>cli(primary,'ROLE').startsWith('slave'));
        compose('restart',...goServices);
        await until(async()=> (await request('/health')).status===200);
        const current=address();
        compose('restart','paperplane_reader_sentinel_1','paperplane_reader_sentinel_2','paperplane_reader_sentinel_3');
        await until(()=>address()===current);
        assert.equal((await request('/health')).status,200);
        console.log('PASS: Go and Sentinel restart retain checkpoint and promoted topology.');

        // Create genuine replication lag: stop one replica, acknowledge a new
        // mutation on the primary+remaining replica, then lose both up-to-date
        // nodes. Sentinel can only promote the recovered lagging replica.
        const lagging=primary;
        const latestPrimary=serviceFor(address());
        const remaining=nodes.find(n=>n!==lagging&&n!==latestPrimary);
        await until(()=>cli(lagging,'HGET',meta,'checkpoint')===cli(latestPrimary,'HGET',meta,'checkpoint'));
        const stale=cli(lagging,'HGET',meta,'checkpoint');
        compose('stop','-t','1',lagging);
        const changed=await request('/api/v2/profile',{Cookie:cookie});
        assert([200,429].includes(changed.status)); await changed.arrayBuffer();
        await until(()=>cli(latestPrimary,'HGET',meta,'checkpoint')!==stale);
        const confirmed=cli(latestPrimary,'HGET',meta,'checkpoint');
        await until(()=>cli(remaining,'HGET',meta,'checkpoint')===confirmed);
        compose('kill','-s','SIGKILL',latestPrimary,remaining);
        compose('start',lagging);
        await until(()=>serviceFor(address())===lagging,90000);
        assert.equal(cli(lagging,'HGET',meta,'checkpoint'),stale);
        // Restore one replica so the refusal cannot merely be explained by
        // min-replicas-to-write; it now follows the stale promoted history.
        compose('start',remaining);
        await until(()=>cli(remaining,'ROLE').startsWith('slave'));
        for(let i=0;i<4;i++)assert.equal((await request('/api/v2/profile',{Cookie:cookie})).status,503);
        compose('restart',...goServices);
        await until(async()=> (await request('/api/v2/profile',{Cookie:cookie})).status===503);
        const status=JSON.parse(run(['compose','-p',project,'-f',file,'exec','-T','paperplane_backend','/app/reader-state','--status'],false,true));
        assert.equal(status.reason,'checkpoint_mismatch');
        console.log('PASS: genuinely lagging promotion stays fenced across both Go restarts; no budget reset, clock deadline or request replay.');
    }

}catch(error){
    if(started){
        try { console.error(compose('logs','--no-color','--tail','12',...['paperplane_reader_state','paperplane_reader_replica_1','paperplane_reader_replica_2'].filter(n=>selection.redisMode==='sentinel'||n==='paperplane_reader_state')).replaceAll(password,'[redacted]')); } catch {}
    }
    throw error;
}finally {
    if(started){try{compose('down','--volumes','--remove-orphans','--timeout','2');}catch{console.error('HA fixture cleanup failed; inspect only project '+project);}}
    // The exact directory was created above; no caller-supplied deletion target.
    assert(temp.startsWith(resolve(tmpdir(),'paperplane-core2-ha-')));
    await rm(temp,{recursive:true,force:true});
}
