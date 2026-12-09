import {spawnSync} from 'node:child_process';
import {readFile,writeFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import assert from 'node:assert/strict';
import {configureCore2Topology,renderGoUpstream} from './core2-topology.mjs';
const root=fileURLToPath(new URL('../',import.meta.url));
function parse(file) {
    const p=spawnSync('docker',['compose','-f',file,'config','--no-interpolate','--no-path-resolution','--no-normalize','--format','json'],{cwd:root,encoding:'utf8'});
    if(p.status!==0)throw Error(p.stderr);return JSON.parse(p.stdout);
}
function yaml(v,indent=0) {
    const pad=' '.repeat(indent);
    if(v===null || typeof v!=='object')return JSON.stringify(v);
    if(Array.isArray(v))return v.length?v.map(x=>pad+'-'+(x&&typeof x==='object'?'\n'+yaml(x,indent+2):' '+JSON.stringify(x))).join('\n'):'[]';
    if(!Object.keys(v).length)return '{}';
    return Object.entries(v).map(([k,x])=>pad+k+':'+(x&&typeof x==='object'&&Object.keys(x).length?'\n'+yaml(x,indent+2):' '+yaml(x))).join('\n');
}
for(const [file,scriptsDir] of [['docker-compose.deploy.yml','./PaperPlane-Core2/deploy'],['PaperPlane-Media/deploy/docker-compose.production.yml','../../PaperPlane-Core2/deploy']]) {
    const original=parse(file),expected=configureCore2Topology(structuredClone(original),{scriptsDir,upstreamConfig:file==='docker-compose.deploy.yml'?'./PaperPlane-Blog/nginx.go-upstream.conf':'./frontend/go-upstream.conf'});
    assert.deepEqual(expected.services.paperplane_db,original.services.paperplane_db);
    assert.deepEqual(expected.services.paperplane_media,original.services.paperplane_media);
    const managed=Object.keys(expected.services).filter(k=>k.startsWith('paperplane_reader_')||k.startsWith('paperplane_backend')||k==='paperplane_frontend');
    if(!process.argv.includes('--write')) {
        for(const k of managed)assert.deepEqual(original.services[k],expected.services[k],`${file}: generated ${k} differs`);
        assert.deepEqual(original.networks.reader_state,expected.networks.reader_state);
        assert.deepEqual(original.services.paperplane_frontend,expected.services.paperplane_frontend);
        continue;
    }
    let source=(await readFile(new URL('../'+file,import.meta.url),'utf8')).replace(/\r\n/g,'\n');
    source=source.replace(/  reader_state:\r?\n(?:    .*\r?\n)*/,'  reader_state:\n'+yaml(expected.networks.reader_state,4)+'\n');
    source=source.replace(/volumes:\r?\n[\s\S]*?(?=\nservices:)/,'volumes:\n'+yaml(expected.volumes,2)+'\n');
    const missing=[];
    for(const k of managed) {
        const block='  '+k+':\n'+yaml(expected.services[k],4)+'\n';
        const re=new RegExp('^  '+k+':\\r?\\n[\\s\\S]*?(?=^  [a-zA-Z_][a-zA-Z0-9_]*:|(?![\\s\\S]))','m');
        if(re.test(source))source=source.replace(re,block);else missing.push(block);
    }
    if(missing.length)source=source.replace('services:\n','services:\n\n'+missing.join('\n'));
    source=source.replace(/services:\n(?:[ \t]*\n)+/,'services:\n\n');
    await writeFile(new URL('../'+file,import.meta.url),source);
    const actual=parse(file);
    assert.deepEqual(actual.services.paperplane_db,original.services.paperplane_db);
    assert.deepEqual(actual.services.paperplane_media,original.services.paperplane_media);
}
console.log('Core2 deployment topology matches the shared generator.');

const upstreamFile=new URL('../PaperPlane-Blog/nginx.go-upstream.conf',import.meta.url);
if(process.argv.includes('--write'))await writeFile(upstreamFile,renderGoUpstream(2));
else assert.equal((await readFile(upstreamFile,'utf8')).replace(/\r\n/g,'\n'),renderGoUpstream(2),'Default Nginx upstream drift');
