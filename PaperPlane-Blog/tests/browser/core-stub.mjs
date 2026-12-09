// Isolated Core introspection adapter; never included in application images.
import {createServer,request as forward} from 'node:http';
const failedRenewals=new Set();
createServer(async (request, response) => {
    if(request.url==='/faults/renew' && request.method==='POST' && process.env.CHECK_MEDIA_UPSTREAM) {
        let body='';for await(const chunk of request) {body+=chunk;if(body.length>256) {response.writeHead(413).end();return;}}
        try {const {id,enabled}=JSON.parse(body);if(!/^[a-f0-9-]{36}$/.test(id)) throw new Error('invalid fixture');if(enabled) failedRenewals.add(id);else failedRenewals.delete(id);response.writeHead(204).end();}
        catch {response.writeHead(400).end();}return;
    }
    response.writeHead(request.url === '/introspect' && request.headers.authorization === 'isolated-admin' && request.headers['x-paperplane-service-token'] === 'isolated-service' ? 204 : 401).end();
}).listen(4180, process.env.CHECK_HOST ?? '127.0.0.1');
// A real HTTP fault boundary works with WebKit's Service Worker networking too;
// Playwright page.route cannot intercept every worker-mediated request.
if(process.env.CHECK_MEDIA_UPSTREAM) createServer((request,response)=>{
    const match=/^\/v2\/playback\/leases\/([a-f0-9-]{36})\/renew$/.exec(request.url);
    if(match && failedRenewals.has(match[1])) {response.writeHead(503,{'content-type':'application/problem+json','cache-control':'no-store'}).end(JSON.stringify({status:503,reason:'dependency_unavailable'}));return;}
    const target=forward(new URL(request.url,process.env.CHECK_MEDIA_UPSTREAM),{method:request.method,headers:request.headers},upstream=>{response.writeHead(upstream.statusCode,upstream.headers);upstream.pipe(response);});
    target.on('error',()=>{if(!response.headersSent) response.writeHead(503);response.end();});
    response.on('close',()=>{if(!response.writableEnded) target.destroy();});request.pipe(target);
}).listen(4179,process.env.CHECK_HOST ?? '127.0.0.1');
