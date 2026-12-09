import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {spawnSync} from 'node:child_process';
import {cloudflareRanges, renderRanges} from './update-cloudflare-ranges.mjs';
const required = ['COMMIT_SHA','MEDIA_MASTER_KEY','MEDIA_SESSION_HMAC_KEY','MEDIA_TURNSTILE_SECRET','MEDIA_TURNSTILE_SITE_KEY','MEDIA_DATABASE_URL','MEDIA_MIGRATION_DATABASE_URL','PAPERPLANE_INTERNAL_SERVICE_TOKEN'];
for (const name of required) assert(process.env[name], `${name} is required`);
assert(/^[a-f0-9]{40}$/.test(process.env.COMMIT_SHA), 'COMMIT_SHA must identify the built source revision');
for (const name of ['MEDIA_MASTER_KEY','MEDIA_SESSION_HMAC_KEY']) {const value=Buffer.from(process.env[name],'base64');assert(value.length===32 && new Set(value).size>1, `${name} must be a random 32-byte secret`);}
assert(process.env.MEDIA_MASTER_KEY !== process.env.MEDIA_SESSION_HMAC_KEY,'Encryption and HMAC keys must differ');
for (const name of ['MEDIA_TURNSTILE_SECRET','MEDIA_TURNSTILE_SITE_KEY']) assert(!/^[123]x/.test(process.env[name]), `${name} must be a production credential`);
assert(process.env.PAPERPLANE_INTERNAL_SERVICE_TOKEN.length >= 32, 'Internal token is too short');
const actual = await readFile(new URL('../PaperPlane-Media/deploy/cloudflare-realip.conf',import.meta.url),'utf8');
assert.equal(actual,renderRanges(await cloudflareRanges()),'Cloudflare ranges changed; update and review the trusted CIDRs');
const reportPath = process.argv.find(v=>v.startsWith('--migration-report='))?.slice('--migration-report='.length);
assert(reportPath,'A verified offline migration report is required');
const report = JSON.parse(await readFile(reportPath,'utf8'));
assert(report.verified === true && report.expectedTracks > 0 && report.convertedTracks === report.expectedTracks && report.failedTracks === 0, 'All source tracks must have verified PPM2 outputs');
const compose = process.argv.find(v=>v.startsWith('--compose='))?.slice('--compose='.length) ?? 'docker-compose.deploy.yml';
function docker(args) {const result=spawnSync('docker',args,{encoding:'utf8'});assert.equal(result.status,0,'Docker configuration could not be inspected');return result.stdout;}
// Do not print compose output: it contains expanded secrets.
const config=JSON.parse(docker(['compose','-f',compose,'config','--format','json']));
assert(!config.services.paperplane_media.ports?.length,'Media port must not be published');
assert.equal(config.services.paperplane_media.environment.MEDIA_TRUSTED_PROXY_PEERS,'172.30.98.2');
assert.equal(config.services.paperplane_frontend.networks.media_proxy.ipv4_address,'172.30.98.2');
assert.equal(config.services.paperplane_media.networks.media_proxy.ipv4_address,'172.30.98.3');
assert.equal(config.networks.media_proxy.internal,true);
function subnet(cidr) {const [ip,bits]=cidr.split('/');const n=ip.split('.').reduce((n,v)=>(n<<8)+Number(v),0)>>>0;const mask=(0xffffffff<<(32-Number(bits)))>>>0;return [(n&mask)>>>0,(n|(~mask))>>>0];}
const desired=subnet('172.30.98.0/28');
const ids=docker(['network','ls','-q']).trim().split(/\s+/).filter(Boolean);
if(ids.length) for(const network of JSON.parse(docker(['network','inspect',...ids]))) for(const entry of network.IPAM?.Config??[]) {
    if(!entry.Subnet || entry.Subnet.includes(':')) continue;
    const existing=subnet(entry.Subnet);
    const overlap=desired[0]<=existing[1] && existing[0]<=desired[1];
    if(overlap) assert(network.Labels?.['com.docker.compose.network']==='media_proxy' && Object.values(network.Containers??{}).every(c=>/^paperplane/.test(c.Name)), 'Proxy subnet overlaps an existing Docker network');
}
console.log('Deployment preflight passed; nginx -t, isolated rehearsal, cache purge and the timed cutover remain required.');
