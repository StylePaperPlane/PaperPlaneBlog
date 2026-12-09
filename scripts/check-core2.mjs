import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
const root=fileURLToPath(new URL('../',import.meta.url));
function run(cmd,args,options={}){const p=spawnSync(cmd,args,{stdio:'inherit',cwd:root,...options});if(p.error||p.status!==0)throw new Error(`${cmd} failed (${p.status??p.error?.code})`);}
run(process.execPath,['--test','scripts/core2-cutover.test.mjs']);
if(process.argv.includes('--docker')){
    run(process.execPath,['scripts/render-core2-topology.mjs']);
    run(process.execPath,['scripts/check-reader-edge.mjs']);
    const name=`paperplane-core2-check-${process.pid}`;
    let network=false,database=false,redis=false;
    try{
        run('docker',['network','create',name]);network=true;
        run('docker',['run','-d','--name',name+'-pg','--network',name,'--network-alias','core2-postgres','-e','POSTGRES_PASSWORD=core2-isolated-only','-e','POSTGRES_DB=core2_check','--health-cmd','pg_isready -U postgres','--health-interval','1s','--health-retries','30','postgres:16']);database=true;
        run('docker',['run','-d','--name',name+'-redis','--network',name,'--network-alias','core2-redis','redis:8.8.0-alpine','redis-server','--requirepass','core2-isolated-redis-password-32bytes','--appendonly','yes','--appendfsync','always','--aof-load-truncated','no','--maxmemory-policy','noeviction']);redis=true;
        let healthy=false;
        for(let i=0;i<30;i++){const p=spawnSync('docker',['inspect','--format','{{.State.Health.Status}}',name+'-pg'],{encoding:'utf8'});if(p.stdout.trim()==='healthy'){healthy=true;break;}Atomics.wait(new Int32Array(new SharedArrayBuffer(4)),0,0,1000);}
        if(!healthy)throw new Error('Isolated PostgreSQL did not become ready');
        run('docker',['run','--rm','--network',name,'-e','GOTOOLCHAIN=local','-e','CORE2_TEST_REDIS_URL=redis://:core2-isolated-redis-password-32bytes@core2-redis:6379/0','-e','CORE2_TEST_DATABASE_URL=postgres://postgres:core2-isolated-only@core2-postgres:5432/core2_check?sslmode=disable','-e','CORE2_TEST_INIT_SCHEMA=1','-v',root+':/repo','-v','paperplane-core2-go-cache:/go','-w','/repo/PaperPlane-Core2','golang:1.27.2-bookworm','sh','-ec',`test -z "$(gofmt -l cmd internal tests)" && go mod download && go vet ./... && go test -race -v -count=1 ./... && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -buildid=' -o /tmp/paperplane-core2 ./cmd/server && go version -m /tmp/paperplane-core2 && ! readelf -S /tmp/paperplane-core2 | grep -E '[.]debug|[.]symtab' && ! readelf -l /tmp/paperplane-core2 | grep INTERP`]);
    }finally{if(redis)run('docker',['rm','-f','-v',name+'-redis']);if(database)run('docker',['rm','-f','-v',name+'-pg']);if(network)run('docker',['network','rm',name]);}
}else{
    if(!process.env.CORE2_TEST_REDIS_URL)throw new Error('CORE2_TEST_REDIS_URL must select the disposable reader Redis fixture');
    const dsn=process.env.CORE2_TEST_DATABASE_URL;
    if(!dsn)throw new Error('CORE2_TEST_DATABASE_URL must select the isolated core2_check database');
    const u=new URL(dsn);if(u.pathname!=='/core2_check'||!['localhost','127.0.0.1','[::1]','core2-postgres'].includes(u.hostname))throw new Error('Production databases are rejected');
    const cwd=resolve(root,'PaperPlane-Core2');
    const format=spawnSync('gofmt',['-l','cmd','internal','tests'],{cwd,encoding:'utf8'});if(format.status!==0||format.stdout.trim())throw new Error('Go formatting check failed');
    run('go',['vet','./...'],{cwd});run('go',['test','-race','-count=1','./...'],{cwd});
    run('go',['build','-trimpath','-ldflags=-s -w -buildid=','-o',process.platform==='win32'?'../deploy-runtime/paperplane-core2.exe':'/tmp/paperplane-core2','./cmd/server'],{cwd,env:{...process.env,CGO_ENABLED:'0'}});
}
console.log('Core2 checks passed.');
