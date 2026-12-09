import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
const root = fileURLToPath(new URL('../', import.meta.url));
const args = new Set(process.argv.slice(2));
const scope = process.argv.find(v => v.startsWith('--scope='))?.split('=')[1] ?? 'all';
if (!['all','frontend','rust','java','go'].includes(scope)) throw new Error('scope must be all, frontend, rust, java or go');
const selected = name => scope === 'all' || scope === name;
function run(command, args, cwd = root, env = process.env) {
    const result = spawnSync(command, args, {cwd, env, stdio: 'inherit', shell: false});
    if (result.error || result.status !== 0) throw new Error(`${command} failed (${result.status ?? result.error?.code})`);
}
if(selected('go')&&!args.has('--skip-core2')) run(process.execPath,[resolve(root,'scripts/check-core2.mjs'),...(args.has('--docker')?['--docker']:[])]);
if(scope==='go') process.exit(0);
function safeTestDatabase(url) {
    const parsed = new URL(url);
    if (!['localhost','127.0.0.1','[::1]','check-postgres'].includes(parsed.hostname) || parsed.pathname !== '/media_check') throw new Error('Checks require an isolated loopback media_check database; production databases are rejected');
}
const frontend = 'npm ci --no-audit --no-fund && npm run media:types:check && npm run blog:types:check && npx tsc --noEmit && npm run lint && npm test && npm run build:check';
const rust = 'cargo fmt --check && cargo clippy --locked --all-targets -- -D warnings && cargo test --locked --all-targets';
if (args.has('--docker')) {
    const suffix = `paperplane-check-${process.pid}`;
    let network = false, database = false;
    try {
        if (selected('rust')) {
            run('docker',['network','create',suffix]); network = true;
            run('docker',['run','-d','--name',`${suffix}-pg`,'--network',suffix,'--network-alias','check-postgres','-e','POSTGRES_PASSWORD=isolated-test-only','-e','POSTGRES_DB=media_check','--health-cmd','pg_isready -U postgres','--health-interval','1s','--health-retries','30','postgres:16']); database = true;
        }
        if(!args.has('--offline')) run('docker',['build','-f','scripts/Dockerfile.check','-t','paperplane-repository-check',root]);
        if(database) {
            let healthy=false;
            for(let attempt=0;attempt<30;attempt++) {const probe=spawnSync('docker',['inspect','--format','{{.State.Health.Status}}',`${suffix}-pg`],{encoding:'utf8'});if(probe.stdout.trim()==='healthy') {healthy=true;break;}Atomics.wait(new Int32Array(new SharedArrayBuffer(4)),0,0,1000);}
            if(!healthy) throw new Error('Disposable PostgreSQL did not become healthy');
        }
        run('docker',['run','--rm',...(network?['--network',suffix]:[]),'-e','DATABASE_URL=postgres://postgres:isolated-test-only@check-postgres:5432/media_check','-v',root+':/repo','-v','paperplane-node-modules:/repo/PaperPlane-Blog/node_modules','-v','paperplane-cargo-cache:/usr/local/cargo','-v','paperplane-rust-target:/repo/PaperPlane-Media/target','-v','paperplane-check-maven:/root/.m2','-v','paperplane-check-java-target:/repo/PaperPlane-Core/target','-v','paperplane-check-browsers:/root/.cache/ms-playwright','paperplane-repository-check','node','scripts/check.mjs','--scope='+scope,'--skip-core2']);
    } finally {
        if (database) run('docker',['rm','-f','-v',`${suffix}-pg`]);
        if (network) run('docker',['network','rm',suffix]);
    }
} else {
    const shell = process.platform === 'win32' ? 'cmd.exe' : 'sh';
    const shellArgs = command => process.platform === 'win32' ? ['/d','/s','/c',command.replaceAll(' && ',' && ')] : ['-ec',command];
    if (selected('rust')) {safeTestDatabase(process.env.DATABASE_URL ?? '');run(shell,shellArgs(rust),resolve(root,'PaperPlane-Media'));}
    if (selected('frontend')) run(shell,shellArgs(frontend),resolve(root,'PaperPlane-Blog'));
    if (selected('java')) run(shell,shellArgs(process.platform === 'win32' ? 'mvnw.cmd -B -ntp verify' : 'sh ./mvnw -B -ntp verify'),resolve(root,'PaperPlane-Core'));
    if (scope === 'all') run(process.execPath,[resolve(root,'scripts/check-browser.mjs')]);
}
console.log('Repository checks passed.');
