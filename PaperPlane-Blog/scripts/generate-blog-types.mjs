import {readFile, writeFile} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
import openapiTS, {astToString, COMMENT_HEADER} from 'openapi-typescript';

export async function generateBlogArtifacts() {
    const contract = JSON.parse(await readFile(new URL('../../PaperPlane-Core2/contracts/openapi.json', import.meta.url), 'utf8'));
    const routes = {};
    for (const [path, methods] of Object.entries(contract.paths)) {
        for (const [method, operation] of Object.entries(methods)) {
            routes[operation.operationId] = {method: method.toUpperCase(), path, binary: !operation.responses['200'].content['application/json']};
        }
    }
    return {
        'schema.d.ts': COMMENT_HEADER + astToString(await openapiTS(contract)),
        'routes.ts': '// Generated from Core2 OpenAPI. Do not edit.\nexport const blogRoutes = ' + JSON.stringify(routes, null, 4) + ' as const;\n',
    };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
    for (const [file, value] of Object.entries(await generateBlogArtifacts())) {
        await writeFile(new URL('../src/features/blog-api/' + file, import.meta.url), value);
    }
}
