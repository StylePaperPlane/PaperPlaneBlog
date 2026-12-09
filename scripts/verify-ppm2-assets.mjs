import {createHash} from 'node:crypto';
import {createReadStream} from 'node:fs';
import {readFile,stat} from 'node:fs/promises';
import {resolve,sep} from 'node:path';
const directory=process.argv.find(v=>v.startsWith('--objects='))?.slice(10);
const reportPath=process.argv.find(v=>v.startsWith('--migration-report='))?.slice(19);
if(!directory || !reportPath) throw new Error('Provide --objects and --migration-report');
const root=resolve(directory),report=JSON.parse(await readFile(reportPath,'utf8'));
if(!report.verified || report.convertedTracks!==report.expectedTracks || report.failedTracks!==0 || report.tracks.length!==report.expectedTracks) throw new Error('Incomplete migration report');
async function verify(path,hash,size) {
    if(!/^[a-f0-9]{64}$/.test(hash) || !new RegExp(`^assets/${hash}\\.(json|init|pp2)$`).test(path)) throw new Error('Invalid content address');
    const file=resolve(root,path);if(!file.startsWith(root+sep)) throw new Error('Unsafe object path');
    const actual=await stat(file);if(size!==undefined && actual.size!==size) throw new Error('Object size mismatch');
    const digest=createHash('sha256');for await(const chunk of createReadStream(file)) digest.update(chunk);
    if(digest.digest('hex')!==hash) throw new Error('Object checksum mismatch');
    return file;
}
let segments=0;
for(const track of report.tracks) {
    if(!track.verified) throw new Error('Unverified track');
    const file=await verify(`assets/${track.manifestSha256}.json`,track.manifestSha256);
    const manifest=JSON.parse(await readFile(file,'utf8'));
    if(manifest.protocol!=='PPM2' || manifest.container!=='fmp4' || manifest.assetId!==track.assetId || manifest.durationMs!==track.durationMs || !manifest.segments.length || manifest.segments.length>8_000) throw new Error('Manifest identity mismatch');
    await verify(manifest.initPath,manifest.initSha256,manifest.initSize);
    for(const [index,segment] of manifest.segments.entries()) {
        if(segment.index!==index || segment.endMs<=segment.startMs || segment.endMs-segment.startMs>6_000 || Buffer.from(segment.nonce,'base64url').length!==12) throw new Error('Invalid segment metadata');
        await verify(segment.cipherPath,segment.sha256,segment.byteLength+16);segments++;
    }
}
console.log(`Verified ${report.expectedTracks} PPM2 assets and ${segments} encrypted segments`);
