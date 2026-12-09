import {readFile} from 'node:fs/promises';
import {generateBlogArtifacts} from './generate-blog-types.mjs';

for (const [file, generated] of Object.entries(await generateBlogArtifacts())) {
    const committed = (await readFile(new URL('../src/features/blog-api/' + file, import.meta.url), 'utf8')).replaceAll('\r\n', '\n');
    if (generated !== committed) {
        console.error(`${file} 与 Go OpenAPI 契约不一致。先导出 Go 契约，再运行 npm run blog:types。`);
        process.exitCode = 1;
    }
}
