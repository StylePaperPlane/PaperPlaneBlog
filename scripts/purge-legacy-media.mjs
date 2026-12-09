// Offline inventory only; this tool never discovers URLs from production.
import {readFile,writeFile} from 'node:fs/promises';
const inventory=process.argv.find(v=>v.startsWith('--inventory='))?.slice(12);
if(!inventory) throw new Error('Provide --inventory=<private JSON array of old ciphertext URLs>');
const origin=new URL(process.env.LEGACY_MEDIA_ORIGIN ?? 'https://media.paperplane.codes');
if(origin.protocol!=='https:') throw new Error('Legacy origin must use HTTPS');
const urls=JSON.parse(await readFile(inventory,'utf8'));
if(!Array.isArray(urls) || !urls.length || urls.length>10_000) throw new Error('Invalid inventory size');
for(const value of urls) {const url=new URL(value);if(url.origin!==origin.origin || !/^\/assets\/[a-f0-9]{64}\.ppm$/.test(url.pathname) || url.search || url.hash) throw new Error('Unexpected legacy media URL');}
const files=[...new Set(urls)];
if(!process.argv.includes('--apply')) {console.log(`Dry run: ${files.length} old ciphertext URLs, ${Math.ceil(files.length/20)} purge batches`);process.exit(0);}
const token=process.env.CLOUDFLARE_API_TOKEN,zone=process.env.CLOUDFLARE_ZONE_ID;
if(!token || !/^[a-f0-9]{32}$/.test(zone ?? '')) throw new Error('Cloudflare cache purge credentials are required');
let purged=0;
for(let index=0;index<files.length;index+=20) {
    const response=await fetch(`https://api.cloudflare.com/client/v4/zones/${zone}/purge_cache`,{method:'POST',headers:{Authorization:`Bearer ${token}`,'content-type':'application/json'},body:JSON.stringify({files:files.slice(index,index+20)}),signal:AbortSignal.timeout(15_000)});
    const result=await response.json();
    if(!response.ok || !result.success) throw new Error('Cloudflare purge failed; keep music paused and retry the inventory');
    purged+=Math.min(20,files.length-index);
}
const report=process.argv.find(v=>v.startsWith('--report='))?.slice(9);
if(report) await writeFile(report,JSON.stringify({verified:true,purged,at:new Date().toISOString()},null,2)+'\n');
console.log(`Purged ${purged} legacy ciphertext URLs`);
