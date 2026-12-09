import assert from 'node:assert/strict';
import {configureCore2Topology,renderGoUpstream,deploymentOptions} from './core2-topology.mjs';
import {readFile,writeFile} from 'node:fs/promises';
import {resolve,isAbsolute,dirname} from 'node:path';
import {fileURLToPath} from 'node:url';

export function prepareCore2Cutover(original,{coreImage,frontendImage,nginxConfig,readerScriptsDir,instances=2,redisMode='sentinel',upstreamConfig=dirname(nginxConfig)+'/go-upstream.conf'}) {
    assert(/^paperplane_core2:[a-f0-9]{40}$/.test(coreImage),'Use a committed Core2 image revision');
    assert(/^paperplane_blog:[a-f0-9]{40}$/.test(frontendImage),'Use the matching committed frontend image');
    assert.equal(coreImage.split(':')[1],frontendImage.split(':')[1],'Core2 and frontend revisions must match');
    assert(isAbsolute(nginxConfig),'Provide the absolute staged Nginx config path');
    assert(isAbsolute(upstreamConfig),'Provide the absolute staged upstream config path');
    const c=structuredClone(original),services=c.services;
    assert(services.paperplane_backend && services.paperplane_frontend && services.paperplane_media && services.paperplane_db,'Expected existing deployment services');
    assert(c.networks.media_proxy?.internal,'Existing dedicated proxy network is required');
    for(const [name,service] of Object.entries(services))if(name!=='paperplane_backend')assert(service.networks?.media_proxy?.ipv4_address!=='172.30.98.4','Go proxy address is already occupied');
    const backend=services.paperplane_backend;
    backend.image=coreImage;delete backend.build;delete backend.ports;
    const old=backend.environment;
    backend.environment={CORE_ENV:'production',CORE_BIND:'0.0.0.0:8080',CORE_DATABASE_URL:'${CORE_DATABASE_URL:?Set existing database URL}',CORE_JWT_SECRET:'${CORE_JWT_SECRET:?Set independent signing key}',CORE_UPLOAD_ROOT:'/paperplane/upload-dir',CORE_TRUSTED_PROXY_PEERS:'172.30.98.2',PAPERPLANE_INTERNAL_SERVICE_TOKEN:old.PAPERPLANE_INTERNAL_SERVICE_TOKEN,LOGIN_TURNSTILE_SECRET:old.LOGIN_TURNSTILE_SECRET,LOGIN_TURNSTILE_HOSTNAME:old.LOGIN_TURNSTILE_HOSTNAME};
    assert(backend.environment.PAPERPLANE_INTERNAL_SERVICE_TOKEN && backend.environment.LOGIN_TURNSTILE_SECRET && backend.environment.LOGIN_TURNSTILE_HOSTNAME,'Existing login/internal configuration required');
    backend.environment.CORE_CRAWL_SECRET='${CORE_CRAWL_SECRET:?Set independent reader protection secret}';
    assert(readerScriptsDir?.startsWith('/'),'Provide an absolute reader scripts directory');
    backend.networks.reader_state={};
    assert(backend.volumes.some(v=>v.target==='/paperplane/upload-dir'),'Reuse the existing image upload directory');
    backend.networks.media_proxy={ipv4_address:'172.30.98.4'};
    const frontend=services.paperplane_frontend;frontend.image=frontendImage;delete frontend.build;
    frontend.volumes=frontend.volumes.filter(v=>!['/etc/nginx/conf.d/default.conf','/usr/share/nginx/html'].includes(v.target));
    frontend.volumes.push({type:'bind',source:nginxConfig,target:'/etc/nginx/conf.d/default.conf',read_only:true});
    configureCore2Topology(c,{scriptsDir:readerScriptsDir,instances,redisMode,upstreamConfig});
    assert.deepEqual(c.services.paperplane_media,original.services.paperplane_media,'Rust deployment must remain identical');
    assert.deepEqual(c.services.paperplane_db,original.services.paperplane_db,'PostgreSQL deployment must remain identical');
    return c;
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
    const option=name=>process.argv.find(v=>v.startsWith(`--${name}=`))?.slice(name.length+3);
    const source=option('compose'),output=option('out');assert(source&&output,'Provide --compose=<no-interpolate JSON> and --out=<new private JSON>');
    const selection=deploymentOptions({instances:Number(option('instances')??2),redisMode:option('redis-mode')??'sentinel'});
    const upstreamConfig=option('upstream-config');assert(upstreamConfig&&isAbsolute(upstreamConfig),'Provide --upstream-config=<new absolute staged file>');
    const result=prepareCore2Cutover(JSON.parse(await readFile(source,'utf8')),{coreImage:option('core-image'),frontendImage:option('frontend-image'),nginxConfig:option('nginx-config'),readerScriptsDir:option('reader-scripts-dir'),...selection,upstreamConfig});
    await writeFile(upstreamConfig,renderGoUpstream(selection.instances),{flag:'wx',mode:0o600});
    await writeFile(output,JSON.stringify(result,null,2)+'\n',{flag:'wx',mode:0o600});
    console.log('Prepared Core2/frontend switch; PostgreSQL and the running Rust configuration are unchanged. No service was deployed.');
}
