import {spawn,spawnSync} from 'node:child_process';
import {mkdtemp,rm,realpath} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {resolve,basename,sep} from 'node:path';
import {tmpdir} from 'node:os';
import {createServer} from 'node:net';
import {setTimeout as delay} from 'node:timers/promises';
const root=fileURLToPath(new URL('../',import.meta.url));
const front=resolve(root,'PaperPlane-Blog'),media=resolve(root,'PaperPlane-Media');
const database=process.env.DATABASE_URL ?? '';
const parsed=new URL(database);
if(!['127.0.0.1','localhost','[::1]','check-postgres'].includes(parsed.hostname) || parsed.pathname!=='/media_check') throw new Error('Browser checks require disposable media_check');
for(const port of [4173,4179,4180,8098]) await new Promise((done,reject)=>{const server=createServer();server.once('error',reject);server.listen(port,'127.0.0.1',()=>server.close(done));});
const temp=await mkdtemp(resolve(tmpdir(),'paperplane-browser-'));
const env={...process.env,DATABASE_URL:database,MIGRATION_DATABASE_URL:database,MEDIA_ENV:'development',MEDIA_BIND:'127.0.0.1:8098',MEDIA_OBJECT_ROOT:resolve(temp,'objects'),MEDIA_UPLOAD_ROOT:resolve(temp,'tmp'),MEDIA_MASTER_KEY:Buffer.alloc(32,9).toString('base64'),MEDIA_SESSION_HMAC_KEY:Buffer.alloc(32,7).toString('base64'),MEDIA_MASTER_KEY_VERSION:'1',MEDIA_PUBLIC_BASE_URL:'http://localhost:4173',MEDIA_ALLOWED_ORIGINS:'http://localhost:4173',CORE_INTROSPECT_URL:'http://127.0.0.1:4180/introspect',PAPERPLANE_INTERNAL_SERVICE_TOKEN:'isolated-service',VITE_MEDIA_BASE_URL:'http://localhost:4173',MEDIA_DEV_PROXY:'http://127.0.0.1:8098',CHECK_HOST:'127.0.0.1'};
delete env.MEDIA_RISK_RULES;
env.CHECK_MANAGED_SERVER='true';
env.VITE_LOGIN_TURNSTILE_SITE_KEY='1x00000000000000000000AA';
env.VITE_HTTP_BASEURL='';
env.CHECK_MEDIA_UPSTREAM='http://127.0.0.1:8098';
env.MEDIA_DEV_PROXY='http://127.0.0.1:4179';
let startedAudio=false;
const children=[];
function run(command,args,cwd=media) {const result=spawnSync(command,args,{cwd,env,stdio:'inherit'});if(result.status!==0) throw new Error(`${command} failed`);}
function start(command,args,cwd) {const child=spawn(command,args,{cwd,env,stdio:'inherit'});children.push(child);child.on('error',error=>console.error(error.message));return child;}
async function ready(url) {for(let i=0;i<80;i++) {try {const result=await fetch(url,{signal:AbortSignal.timeout(1000)});if(result.ok) return;}catch{}await delay(500);}throw new Error(`Test service did not start: ${url}`);}
try {
    run('cargo',['run','--locked','--example','seed_browser']);
    run('cargo',['build','--locked','--bin','paperplane-media']);
    start(process.execPath,[resolve(front,'tests/browser/core-stub.mjs')],front);
    start(resolve(media,`target/debug/paperplane-media${process.platform==='win32'?'.exe':''}`),[],media);
    await ready('http://127.0.0.1:8098/health');
    start(process.execPath,[resolve(front,'node_modules/vite/bin/vite.js'),'--host','0.0.0.0','--port','4173','--strictPort'],front);
    await ready('http://localhost:4173/tests/browser/player.html');
    run(process.execPath,[resolve(front,'node_modules/@playwright/test/cli.js'),'install',...(process.env.CHECK_BROWSER_DEPS_READY==='true'?[]:['--with-deps']),'chromium','firefox','webkit'],front);
    // Dependency installation can initialize /etc/machine-id, changing Pulse's
    // default socket. Start afterwards and use an explicit private socket.
    if(process.platform==='linux' && spawnSync('pulseaudio',['--check']).status!==0) {
        const socket=resolve(temp,'pulse-native');
        run('pulseaudio',['--start','--exit-idle-time=-1','--load=module-null-sink',`--load=module-native-protocol-unix socket=${socket} auth-anonymous=1`]);
        env.PULSE_SERVER=`unix:${socket}`;
        startedAudio=true;
        run('pactl',['list','short','sinks']);
    }
    run(process.execPath,[resolve(front,'node_modules/@playwright/test/cli.js'),'test'],front);
} finally {
    for(const child of children.reverse()) child.kill();
    for(const child of children) if(child.exitCode===null) await Promise.race([new Promise(done=>child.once('exit',done)),delay(3000)]);
    const target=await realpath(temp),parent=await realpath(tmpdir());
    if(target.startsWith(parent+sep) && basename(target).startsWith('paperplane-browser-')) await rm(target,{recursive:true,force:true});
    if(startedAudio) spawnSync('pulseaudio',['--kill']);
}
