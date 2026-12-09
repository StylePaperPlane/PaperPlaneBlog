import {test} from 'node:test';
import assert from 'node:assert/strict';
import {prepareCore2Cutover} from './prepare-core2-cutover.mjs';
import {configureCore2Topology,renderGoUpstream} from './core2-topology.mjs';
const revision='1'.repeat(40);
const options={coreImage:`paperplane_core2:${revision}`,frontendImage:`paperplane_blog:${revision}`,nginxConfig:'/opt/paperplane/releases/test/nginx.conf',readerScriptsDir:'/opt/paperplane/releases/test/reader'};
const fixture=()=>({networks:{media_proxy:{internal:true}},services:{
    paperplane_db:{image:'postgres:16',volumes:[{source:'/existing/pgdata',target:'/var/lib/postgresql/data'}]},
    paperplane_media:{image:'paperplane_media:existing',environment:{MEDIA_MASTER_KEY:'${PRIVATE_MASTER}'},volumes:[{source:'/existing/ppm2',target:'/data/objects'}],networks:{media_proxy:{ipv4_address:'172.30.98.3'}}},
    paperplane_backend:{image:'java:existing',environment:{SPRING_DATASOURCE_URL:'jdbc:existing',PAPERPLANE_INTERNAL_SERVICE_TOKEN:'${INTERNAL}',LOGIN_TURNSTILE_SECRET:'${LOGIN}',LOGIN_TURNSTILE_HOSTNAME:'blog.example'},networks:{paperplane_network:{aliases:['paperplane-core']}},volumes:[{source:'/existing/uploads',target:'/paperplane/upload-dir'}]},
    paperplane_frontend:{image:'frontend:existing',volumes:[{source:'/existing/ppm2',target:'/srv/paperplane-media'},{source:'/old/nginx.conf',target:'/etc/nginx/conf.d/default.conf'}],networks:{media_proxy:{ipv4_address:'172.30.98.2'}}}
}});
test('switch preserves exact Rust/DB settings and original input',()=>{const input=fixture(),copy=structuredClone(input);const result=prepareCore2Cutover(input,options);assert.deepEqual(input,copy);assert.deepEqual(result.services.paperplane_db,input.services.paperplane_db);assert.deepEqual(result.services.paperplane_media,input.services.paperplane_media);assert.equal(result.services.paperplane_backend.environment.SPRING_DATASOURCE_URL,undefined);assert.equal(result.services.paperplane_backend.networks.media_proxy.ipv4_address,'172.30.98.4');assert(result.services.paperplane_backend.environment.CORE_CRAWL_REDIS_URL);assert.equal(result.services.paperplane_reader_state.ports,undefined);assert.equal(result.networks.reader_state.internal,true);assert.equal(result.services.paperplane_reader_state.volumes[0].source,'reader_redis_data');});
test('switch rejects mixed revisions or occupied proxy address',()=>{assert.throws(()=>prepareCore2Cutover(fixture(),{...options,frontendImage:'paperplane_blog:'+'2'.repeat(40)}));const occupied=fixture();occupied.services.paperplane_media.networks.media_proxy.ipv4_address='172.30.98.4';assert.throws(()=>prepareCore2Cutover(occupied,options));});
test('HA topology uses shared storage, two isolated Go peers and six private Redis processes',()=>{
    const c=prepareCore2Cutover(fixture(),options),a=c.services.paperplane_backend,b=c.services.paperplane_backend_2;
    assert.equal(b.networks.media_proxy.ipv4_address,'172.30.98.5');assert.deepEqual(a.volumes,b.volumes);assert.deepEqual(a.environment,b.environment);assert(!a.ports&&!b.ports);
    const processes=Object.entries(c.services).filter(([k])=>k.startsWith('paperplane_reader_'));assert.equal(processes.length,6);
    for(const [,s] of processes){assert(!s.ports);assert.deepEqual(Object.keys(s.networks),['reader_state']);assert(s.volumes.some(v=>v.target==='/data'&&v.type==='volume'));}
    assert.equal(c.networks.reader_state.ipam.config[0].subnet,'172.30.99.0/27');assert(c.services.paperplane_frontend.depends_on.paperplane_backend_2);
    const occupied=fixture();occupied.services.unrelated={networks:{media_proxy:{ipv4_address:'172.30.98.5'}}};assert.throws(()=>prepareCore2Cutover(occupied,options));
});
for(const instances of [1,2])for(const redisMode of ['standalone','sentinel'])test(`${instances} Go / ${redisMode} deployment is independent and removes stale dependencies`,()=>{
    const input=fixture(),c=prepareCore2Cutover(input,{...options,instances,redisMode});
    const peers=Object.keys(c.services).filter(k=>/^paperplane_backend(?:_2)?$/.test(k));assert.equal(peers.length,instances);
    assert.equal(Object.keys(c.services).filter(k=>k.startsWith('paperplane_reader_')).length,redisMode==='sentinel'?6:1);
    assert.equal(c.services.paperplane_backend.environment.CORE_CRAWL_REDIS_MODE,redisMode);
    assert.equal(c.services.paperplane_reader_state.environment.READER_REDIS_MODE,redisMode);
    assert.equal((renderGoUpstream(instances).match(/server 172/g)||[]).length,instances);
    assert.equal(c.services.paperplane_backend.environment.CORE_DB_MAX_CONNECTIONS,String(10/instances));
    assert.equal(c.services.paperplane_backend.environment.CORE_CRAWL_CHECKPOINT_PATH,'/data/reader-checkpoint/state.json');
    assert.equal(c.services.paperplane_backend.volumes.filter(v=>v.target==='/data/reader-checkpoint').length,1);
    assert(c.volumes.reader_checkpoint);
    if(instances===1){assert(!c.services.paperplane_backend_2);assert(!c.services.paperplane_frontend.depends_on.paperplane_backend_2);}
    const resized=configureCore2Topology(structuredClone(c),{scriptsDir:options.readerScriptsDir,instances:1,redisMode:'standalone'});
    assert.equal(Object.keys(resized.services).filter(k=>k.startsWith('paperplane_reader_')).length,1);
    assert(!resized.services.paperplane_backend_2);
    for(const [name,s] of Object.entries(resized.services))for(const dependency of Object.keys(s.depends_on||{}))assert(resized.services[dependency],`${name}: dangling dependency ${dependency}`);
    // Generating a smaller plan must not remove references to retained state volumes.
    if(redisMode==='sentinel')assert(resized.volumes.reader_sentinel_1_data);
    assert.deepEqual(c.services.paperplane_db,input.services.paperplane_db);assert.deepEqual(c.services.paperplane_media,input.services.paperplane_media);
});
test('unsupported instance and cache counts are rejected',()=>{
    for(const instances of [0,3,1.5])assert.throws(()=>prepareCore2Cutover(fixture(),{...options,instances}));
    assert.throws(()=>prepareCore2Cutover(fixture(),{...options,redisMode:'external'}));
});
