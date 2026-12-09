// Read-only deployment preflight. Does not expand or print environment secrets.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url));
const option=k=>process.argv.find(v=>v.startsWith(`--${k}=`))?.slice(k.length+3);
const file=option('compose'),project=option('project');
assert(file&&project&&/^[a-z0-9][a-z0-9_-]*$/.test(project),'Use --compose=<staged file> --project=<existing Compose project name>');
function docker(args){const p=spawnSync('docker',args,{cwd:root,encoding:'utf8'});if(p.status!==0)throw Error('Docker preflight failed; inspect private configuration locally');return p.stdout.trim();}
const c=JSON.parse(docker(['compose','-f',resolve(file),'config','--no-interpolate','--no-path-resolution','--format','json']));
assert.equal(c.networks.reader_state.internal,true);
assert.equal(c.networks.reader_state.ipam.config[0].subnet,'172.30.99.0/27');
const a=c.services.paperplane_backend,b=c.services.paperplane_backend_2;
assert(a);assert(!a.ports);
assert.equal(a.environment.CORE_ENV,'production');assert.equal(a.environment.CORE_TRUSTED_PROXY_PEERS,'172.30.98.2');
assert.equal(a.networks.media_proxy.ipv4_address,'172.30.98.4');
assert.equal(a.environment.CORE_CRAWL_CHECKPOINT_PATH,'/data/reader-checkpoint/state.json');
assert(a.volumes.some(v=>v.type==='volume'&&v.source==='reader_checkpoint'&&v.target==='/data/reader-checkpoint'&&!v.read_only),'Shared durable checkpoint volume required');
const checkpoint=c.volumes.reader_checkpoint;
assert(checkpoint&&!checkpoint.external&&!checkpoint.driver_opts&&(!checkpoint.driver||checkpoint.driver==='local'),'Checkpoint must use an ordinary local named volume');
if(b){assert(!b.ports);assert.deepEqual(a.environment,b.environment);assert.deepEqual(a.volumes,b.volumes);assert.equal(b.networks.media_proxy.ipv4_address,'172.30.98.5');}
const mode=a.environment.CORE_CRAWL_REDIS_MODE;assert(['standalone','sentinel'].includes(mode));
const readerProcesses=Object.entries(c.services).filter(([name])=>name.startsWith('paperplane_reader_'));
assert.equal(readerProcesses.length,mode==='sentinel'?6:1,'Redis process count differs from selected topology');
for(const [,s] of readerProcesses){assert(!s.ports);assert.deepEqual(Object.keys(s.networks),['reader_state']);}
assert(c.services.paperplane_frontend.volumes.some(v=>v.target==='/etc/nginx/paperplane-go-upstream.conf'&&v.read_only),'Generated upstream mount required');
function range(cidr){const [ip,bits]=cidr.split('/');if(ip.includes(':'))return null;const n=Number(bits);assert(n>=0&&n<=32);const value=ip.split('.').reduce((a,v)=>(a<<8n)+BigInt(v),0n),size=1n<<BigInt(32-n);return [value/size*size,value/size*size+size-1n];}
const targets=[['media_proxy','172.30.98.0/28'],['reader_state','172.30.99.0/27']];
const ids=docker(['network','ls','-q']).split(/\s+/).filter(Boolean);
if(ids.length)for(const network of JSON.parse(docker(['network','inspect',...ids]))) {
    for(const config of network.IPAM.Config??[]){if(!config.Subnet)continue;const r=range(config.Subnet);if(!r)continue;
        for(const [name,subnet] of targets){const t=range(subnet);if(r[0]>t[1]||t[0]>r[1])continue;
            assert(network.Labels?.['com.docker.compose.project']===project&&network.Labels?.['com.docker.compose.network']===name&&config.Subnet===subnet,`Docker network ${network.Name} conflicts with ${name}; resolve the subnet before deploying`);
        }
    }
}
console.log('Core2 preflight passed: selected Go/Redis topology, shared mounts, private Redis and nonconflicting proxy/state networks. No service changed.');
