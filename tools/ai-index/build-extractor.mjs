import {writeFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {build} from 'esbuild';
const result = await build({metafile:true,entryPoints:[fileURLToPath(new URL('./extractor-entry.mjs',import.meta.url))],outfile:fileURLToPath(new URL('./extractor.mjs',import.meta.url)),banner:{js:"import {createRequire} from 'node:module'; const require=createRequire(import.meta.url);"},bundle:true,platform:'node',format:'esm',target:'node22',external:['@openzim/libzim','@chonkiejs/token'],plugins:[{name:'platform-logging-only',setup(b){b.onResolve({filter:/^@adonisjs\/core\/services\/logger$/},()=>({path:'logger',namespace:'platform'}));b.onResolve({filter:/^bullmq$/},()=>({path:'bullmq',namespace:'platform'}));b.onLoad({filter:/.*/,namespace:'platform'},args=>({contents:args.path==='logger'?'export default {info(){},debug(){},warn(){},error(){}}':'export class UnrecoverableError extends Error {}',loader:'js'}));}}]});

await writeFile(fileURLToPath(new URL('./extractor-metafile.json',import.meta.url)),JSON.stringify(result.metafile,null,2));
