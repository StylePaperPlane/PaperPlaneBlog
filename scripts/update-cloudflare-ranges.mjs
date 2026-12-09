import {isIP} from 'node:net';
import {writeFile, rename} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
export async function cloudflareRanges() {
    const groups = await Promise.all([4,6].map(async version => {
        const response = await fetch(`https://www.cloudflare.com/ips-v${version}`, {signal: AbortSignal.timeout(10_000)});
        if (!response.ok) throw new Error('Cloudflare range download failed');
        const text = await response.text();
        if (text.length > 16_384) throw new Error('Unexpected range response');
        const cidrs = text.trim().split(/\s+/);
        if (cidrs.length < 3 || cidrs.length > 100) throw new Error('Unexpected range count');
        for (const cidr of cidrs) {
            const [ip, prefix, extra] = cidr.split('/');
            if (extra || isIP(ip) !== version || !/^\d+$/.test(prefix) || Number(prefix) < (version === 4 ? 8 : 16) || Number(prefix) > (version === 4 ? 32 : 128)) throw new Error('Unsafe Cloudflare CIDR');
        }
        return cidrs;
    }));
    return groups.flat();
}
export function renderRanges(cidrs) {
    return '# Generated from https://www.cloudflare.com/ips-v4 and /ips-v6. Run scripts/update-cloudflare-ranges.mjs.\n'
        + cidrs.map(cidr => `set_real_ip_from ${cidr};`).join('\n')
        + '\nreal_ip_header CF-Connecting-IP;\nreal_ip_recursive on;\ngeo $realip_remote_addr $paperplane_cloudflare_peer {\n  default 0;\n'
        + cidrs.map(cidr => `  ${cidr} 1;`).join('\n') + '\n}\n';
}
if (process.argv[1] === fileURLToPath(import.meta.url)) {
    const path = new URL('../PaperPlane-Media/deploy/cloudflare-realip.conf', import.meta.url);
    const temporary = fileURLToPath(path) + '.tmp';
    await writeFile(temporary, renderRanges(await cloudflareRanges()));
    await rename(temporary, path);
    console.log('Cloudflare range configuration updated; validate nginx -t before reloading.');
}
