import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url));
for(const [instances,redisMode] of [[1,'standalone'],[2,'standalone'],[1,'sentinel'],[2,'sentinel']]) {
    const full=instances===2&&redisMode==='sentinel';
    console.log(`Checking ${instances} Go / ${redisMode}${full?' including real failover recovery':' deployment smoke'}`);
    const p=spawnSync(process.execPath,['scripts/check-core2-ha.mjs',`--instances=${instances}`,`--redis-mode=${redisMode}`,...(full?[]:['--smoke-only'])],{cwd:root,stdio:'inherit'});
    if(p.status!==0)throw Error('Deployment matrix failed; disposable child cleans its own fixtures');
}
