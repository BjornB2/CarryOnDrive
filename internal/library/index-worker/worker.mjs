// CarryOn native platform orchestration; original NOMAD extraction is in extractor.mjs.
import {spawn} from 'node:child_process';
import {createReadStream} from 'node:fs';
import {createHash,randomBytes} from 'node:crypto';
import * as fs from 'node:fs/promises';
import path from 'node:path';
import os from 'node:os';
import net from 'node:net';
import {fileURLToPath} from 'node:url';
import {setImmediate as yieldNow} from 'node:timers/promises';
import {Archive} from '@openzim/libzim';
import {embeddingHTTPError,embeddingStderrDiagnostics,embeddingStartupError} from './embedding-diagnostics.mjs';
import {embeddingPerformance,e5Performance} from './embedding-performance.mjs';
import {LocalEmbeddingRunner,embeddingFallbackEligible,embeddingVectors} from './embedding-runner.mjs';
import {IndexBatch} from './index-batch.mjs';
import {E5Embedding,E5_MODEL,E5_IDENTITY,E5_DIMENSIONS} from './e5-embedding.mjs';
import {ZIMExtractionService,extractStructuredContent,dedupeZimChunks,chunkTextHash,TokenChunker} from './extractor.mjs';

const here=path.dirname(fileURLToPath(import.meta.url));
const model='nomic-embed-text:v1.5', digest='970aa74c0a90ef7482477cf803618e776e173c007bf957f635f1015bfcfef0e6';
const nomicIdentity=model+'@'+digest+';nomad893c8034;character3000-overlap300;doc-search_document-query-search_query;768';
let identity=nomicIdentity,dimensions=768,e5,e5Metrics;
const controller=new AbortController();let stopping=false,ollama,fallbackRunner,fallbackPerformance,workdir,request,host;
const embeddingDiagnostics=embeddingStderrDiagnostics();
function emit(value){process.stdout.write(JSON.stringify(value)+'\n')}
function cancel(){stopping=true;controller.abort()}
process.on('SIGINT',cancel);process.on('SIGTERM',cancel);
const check=()=>controller.signal.throwIfAborted();
const hash=text=>createHash('sha256').update(text).digest('hex');
async function exists(file){try{await fs.access(file);return true}catch{return false}}
async function command(exe,args,{timeout=30000}={}){
 return new Promise((resolve,reject)=>{let out='',err='';const p=spawn(exe,args,{windowsHide:true,stdio:['ignore','pipe','pipe']});const timer=setTimeout(()=>p.kill('SIGKILL'),timeout);p.stdout.on('data',chunk=>{out+=chunk;if(out.length>8*1024*1024)p.kill('SIGKILL')});p.stderr.on('data',chunk=>{err=(err+chunk).slice(-4096)});p.once('error',reject);p.once('close',code=>{clearTimeout(timer);code===0?resolve(JSON.parse(out)):reject(Error('SQLite helper failed: '+err.slice(0,512)))})});
}
async function temporary(name,value){const file=path.join(workdir,name);await fs.writeFile(file,typeof value==='string'?value:JSON.stringify(value),{mode:0o600});return file}
async function status(db,hashes){const started=performance.now();try{let args=['-mode',request.Operation==='index'?'recover-status':'status','-db',db];if(hashes)args.push('-input',await temporary('hashes.json',hashes));return await command(request.Helper,args)}finally{e5Metrics?.status(performance.now()-started)}}
async function commit(db,rows,state){check();const input=await temporary('batch.jsonl',rows.map(({_e5Tokens,...row})=>JSON.stringify(row)).join('\n')+(rows.length?'\n':''));const checkpoint=await temporary('checkpoint.json',state);const started=performance.now();try{return await command(request.Helper,['-mode','upsert','-db',db,'-dims',String(dimensions),'-model',identity,'-input',input,'-state',checkpoint])}finally{const ms=performance.now()-started;fallbackPerformance?.commit(ms);e5Metrics?.commit(ms)}}
async function http(route,body){check();const response=await fetch(host+route,{method:body?'POST':'GET',headers:{'Content-Type':'application/json'},body:body?JSON.stringify(body):undefined,signal:AbortSignal.any([controller.signal,AbortSignal.timeout(120000)])});if(!response.ok){const error=await embeddingHTTPError(response,route,embeddingDiagnostics);if(route==='/api/embed')error.embeddingHTTPStatus=response.status;throw error;}return response.json()}
async function startOllama(){
 if(ollama)return;
 const blob=path.join(request.ModelRoot,'blobs','sha256-'+digest);const stat=await fs.stat(blob);if(!stat.isFile()||stat.size<200000000)throw Error('Missing local Nomic model');
 const checksum=createHash('sha256');for await(const data of createReadStream(blob)){check();checksum.update(data)}if(checksum.digest('hex')!==digest)throw Error('Local Nomic model digest mismatch');
 const port=await new Promise((resolve,reject)=>{const server=net.createServer();server.once('error',reject);server.listen(0,'127.0.0.1',()=>{const p=server.address().port;server.close(()=>resolve(p))})});host='http://127.0.0.1:'+port;
 const env={...process.env,OLLAMA_HOST:'127.0.0.1:'+port,OLLAMA_MODELS:request.ModelRoot,OLLAMA_NO_CLOUD:'1',OLLAMA_NUM_PARALLEL:'1',OLLAMA_MAX_LOADED_MODELS:'1',OLLAMA_MAX_QUEUE:'4',OLLAMA_KEEP_ALIVE:'30s',GOMAXPROCS:'2',OMP_NUM_THREADS:'2',OPENBLAS_NUM_THREADS:'2',VECLIB_MAXIMUM_THREADS:'2'};
 // Inherit the Go-owned process group so its bounded fallback can reap all children.
 ollama=spawn(path.join(here,'ollama',process.platform==='win32'?'ollama.exe':'ollama'),['serve'],{windowsHide:true,env,cwd:path.join(here,'ollama'),stdio:['ignore','ignore','pipe']});let error;ollama.once('error',e=>{error=e});ollama.stderr.on('data',chunk=>embeddingDiagnostics.push(chunk));
 for(let attempt=0;attempt<120;attempt++){check();if(error)throw error;if(ollama.exitCode!==null)throw embeddingStartupError('exited',embeddingDiagnostics);try{await http('/api/version');return}catch(e){check();await new Promise(r=>setTimeout(r,250))}}
 throw embeddingStartupError('timed out',embeddingDiagnostics);
}
async function fallbackEmbed(input){await fallbackRunner.start();const started=performance.now();let successful=false;try{const vectors=await fallbackRunner.embed(input);successful=true;return vectors}finally{fallbackPerformance.embedding(performance.now()-started,input.length,successful)}}
async function embed(texts,prefix){
 const input=texts.map(text=>prefix+text);
 if(fallbackRunner)return fallbackEmbed(input);
 await startOllama();
 try{return embeddingVectors((await http('/api/embed',{model,input,truncate:true,options:{num_ctx:8192,num_thread:2},keep_alive:'30s'})).embeddings,texts.length)}
 catch(error){
  if(!embeddingFallbackEligible(error,request.EmbeddingRunner,controller.signal))throw error;
  // Reap the failed provider before loading the same model through another engine.
  await stopOllama();check();
  emit({Stage:'prepare',Diagnostic:'embedding-fallback-llama-cpu'});
  fallbackPerformance=embeddingPerformance({emit});
  fallbackRunner=new LocalEmbeddingRunner({onCapabilities:Capabilities=>emit({Stage:'prepare',Diagnostic:'embedding-capabilities',Capabilities}),runner:request.EmbeddingRunner,model:path.join(request.ModelRoot,'blobs','sha256-'+digest),signal:controller.signal});
  return fallbackEmbed(input);
 }
}
async function stopOllama(){
 if(!ollama)return;const child=ollama;
 const closed=new Promise(resolve=>{if(child.exitCode!==null||child.signalCode!==null)resolve();else child.once('close',resolve)});
 if(child.exitCode===null&&child.signalCode===null){child.kill('SIGTERM');let timer;await Promise.race([closed,new Promise(resolve=>{timer=setTimeout(resolve,3000)})]);clearTimeout(timer);if(child.exitCode===null&&child.signalCode===null)child.kill('SIGKILL')}
 let timer;const reaped=await Promise.race([closed.then(()=>true),new Promise(resolve=>{timer=setTimeout(()=>resolve(false),3000)})]);clearTimeout(timer);if(!reaped)throw Error('Private embedding service did not stop');ollama=null;
}
async function verifySource(source){
 if(!source||typeof source.ID!=='string'||typeof source.File!=='string'||typeof source.Fingerprint!=='string')throw Error('Invalid source');
 const stat=await fs.stat(source.File,{bigint:true});if(!stat.isFile())throw Error('Source is not a regular file');const fingerprint=hash(source.ID+'\0'+stat.size+'\0'+stat.mtimeNs);if(fingerprint!==source.Fingerprint)throw Error('Source fingerprint changed');
}
function progress(source,state,complete=false){emit({Stage:'index',SourceID:source.ID,Read:state.read||0,Total:complete?state.read||0:state.total||0,Chunks:state.chunks||0,Cursor:state.cursor||0,Complete:complete})}
async function indexSource(source){
 check();await verifySource(source);const db=path.join(request.DBDir,hash(source.ID)+'.sqlite');let saved=await status(db);
 if(saved.exists&&saved.metadata.model!==identity&&e5)throw Error('Existing index uses a different embedding model');
 if(saved.exists&&(saved.metadata.model!==identity||saved.metadata.fingerprint!==source.Fingerprint)){
  // Retain prior index bytes for review; never mix a replaced source or model.
  await fs.rename(db,db+'.previous-'+Date.now()+'-'+randomBytes(3).toString('hex'));saved={exists:false};
 }
 let state=saved.state||{fingerprint:source.Fingerprint,cursor:0,chunk_offset:0,read:0,chunks:0,skipped:0,complete:false};if(state.complete){progress(source,state,true);return}
 const extractor=new ZIMExtractionService(),chunker=await TokenChunker.create({chunkSize:3000,chunkOverlap:300});
 let archive,pages,range,totalDirents;
 if(source.CacheFile){if((await fs.stat(source.CacheFile)).size>64*1024*1024)throw Error('Validated text cache exceeds 64MiB limit');const cached=JSON.parse(await fs.readFile(source.CacheFile,'utf8'));pages=Array.isArray(cached)?cached:cached.Pages;if(!Array.isArray(pages)||!pages.every(p=>typeof p==='string'))throw Error('Invalid validated text cache');range=pages.map((text,i)=>({text,path:String(i+1),title:'Page '+(i+1)})).slice(state.cursor);totalDirents=pages.length;state.total=pages.length}
 else if(source.Format&&String(source.Format).toUpperCase()!=='ZIM'){emit({Stage:'unsupported',SourceID:source.ID,Error:'No validated text cache available',Read:state.read,Total:0,Chunks:state.chunks,Cursor:state.cursor,Complete:false});return}
 else {const magic=await fs.open(source.File,'r');try{const bytes=Buffer.alloc(4);await magic.read(bytes,0,4,0);if(bytes.readUInt32LE(0)!==0x044d495a)throw Error('Invalid ZIM header')}finally{await magic.close()}archive=new Archive(source.File);try{const counter=archive.getMetadata('Counter');let count=0;for(const entry of counter.split(';')){const at=entry.lastIndexOf('=');const mime=entry.slice(0,at),n=Number(entry.slice(at+1));if((mime==='text/html'||mime==='application/xhtml+xml')&&Number.isInteger(n)&&n>=0)count+=n}if(count>0)state.total=count}catch{}const entries=archive.iterByPath();totalDirents=entries.size;if(state.cursor>totalDirents)throw Error('Source cursor is past archive end');range=state.cursor?entries.offset(state.cursor,entries.size):entries}
 progress(source,state);
 const pending=new IndexBatch({maxRows:e5?e5.batchRows:8,embed:async(texts,rows)=>{if(!e5)return embed(texts,'search_document: ');const started=performance.now();let successful=false;try{const vectors=await e5.embedDocuments(texts,rows);successful=true;return vectors}finally{e5Metrics.embedding(performance.now()-started,texts.length,successful)}},commit:(rows,checkpoint)=>commit(db,rows,checkpoint),check,committed:checkpoint=>{state=checkpoint;saved.exists=true;progress(source,state,!!state.complete)}});
 for(const entry of range){
  check();const dirent=state.cursor;let sections=[],title,entryPath,isArticle=false;
  try{
   if(pages){isArticle=true;title=entry.title;entryPath=entry.path;sections=[{text:entry.text,heading:title}]}
   else if(extractor.isArticleEntry(entry)){
    isArticle=true;title=entry.title||entry.path;entryPath=entry.path;
    if(Number(entry.item.size)>8*1024*1024)throw Error('HTML exceeds 8MiB extraction cap');
    const html=extractor.getCleanedHTMLString(entry.item.data.data);
    sections=(extractor.chooseChunkingStrategy(html)==='structured'?extractStructuredContent(html).sections.map(s=>({text:s.text,heading:s.heading})):[{text:extractor.extractTextFromHTML(html)||'',heading:title}]).filter(s=>s.text.trim());
   }
  }catch(error){state.skipped++;emit({Stage:'skip',SourceID:source.ID,Cursor:dirent,Error:error.message})}
  if(!isArticle){state={...state,cursor:dirent+1,chunk_offset:0};await pending.advance(state);await yieldNow();continue}
  const hashes=sections.map(section=>chunkTextHash(section.text));const seen=saved.exists?(await status(db,hashes)).seen_section_hashes:[];
  const kept=dedupeZimChunks(sections,new Set([...seen,...hashes.filter(hash=>pending.hasSection(hash))])).kept;let chunks=[];
  for(const section of kept){check();const parts=await chunker.chunk(section.chunk.text);for(let i=0;i<parts.length;i++){const text=parts[i].text;if(!text.trim())continue;if(!text.isWellFormed()){state.skipped++;continue}const row={id:hash(source.ID+'\0'+section.hash+'\0'+i),source_id:source.ID,path:entryPath,title:source.Title+' · '+title+(section.chunk.heading&&section.chunk.heading!==title?' · '+section.chunk.heading:''),text};if(e5){const windows=await e5.documentWindows(text);for(let n=0;n<windows.length;n++)chunks.push({...row,id:hash(row.id+'\0e5-window-'+n),_e5Tokens:windows[n]})}else chunks.push(row)}}
  let offset=state.chunk_offset||0;if(offset>chunks.length)throw Error('Article checkpoint exceeds reconstructed chunks');
  while(offset<chunks.length){check();if(e5)pending.maxRows=e5.batchRows;const next=offset+1,finished=next===chunks.length;state={...state,cursor:finished?dirent+1:dirent,chunk_offset:finished?0:next,read:state.read+(finished?1:0),chunks:state.chunks+1};await pending.add(chunks[offset],state,finished?kept.map(section=>section.hash):[],finished?1:0);offset=next;await yieldNow()}
  if(!chunks.length){state={...state,cursor:dirent+1,chunk_offset:0,read:state.read+1};await pending.advance(state)}
  await yieldNow();
 }
 await verifySource(source);state={...state,cursor:totalDirents,chunk_offset:0,complete:true};await pending.flush(state);progress(source,state,true);archive=null;
}
async function querySources(){
 const sources=request.Sources||[],allowed=new Set(sources.map(source=>source.ID));const dbs=[],covered=[];
 for(const source of sources){check();await verifySource(source);const file=path.join(request.DBDir,hash(source.ID)+'.sqlite');if(!await exists(file))continue;const s=await status(file);if(s.metadata.model!==identity||s.metadata.fingerprint!==source.Fingerprint)continue;if(s.rows>0)dbs.push({File:file,SourceIDs:[source.ID],Model:identity});if(s.state?.complete)covered.push(source.ID)}
 if(request.SeedManifest){const manifest=JSON.parse(await fs.readFile(request.SeedManifest,'utf8'));for(const seed of manifest.Databases||[]){const ids=(seed.SourceIDs||[]).filter(id=>allowed.has(id));if(!ids.length)continue;const s=await status(seed.File);if(Number(s.metadata.dimensions)!==dimensions||s.metadata.model!==seed.Model||(e5?seed.Model!==identity:!seed.Model.startsWith(model)))continue;dbs.push({...seed,SourceIDs:ids})}}
 if(!dbs.length){emit({Stage:'query',Hits:[],CoveredIDs:covered,Complete:true});return}
 let vectors;if(e5){const started=performance.now();try{vectors=await e5.embedQuery(request.Query)}finally{e5Metrics.embedding(performance.now()-started,vectors?.length||0,!!vectors)}}else vectors=await embed([request.Query],'search_query: ');let hits=[];
 const retain=hit=>{hits.push(hit);hits.sort((a,b)=>b.Score-a.Score);const seen=new Set();hits=hits.filter(value=>{const key=value.ID+'\0'+value.Path+'\0'+hash(value.Text);if(seen.has(key))return false;seen.add(key);return true}).slice(0,6)};
 for(let index=0;index<vectors.length;index++){const qfile=await temporary('query-'+index+'.json',vectors[index]);for(const db of dbs){check();const result=await command(request.Helper,['-mode','query','-db',db.File,'-query',qfile,'-k',e5?'96':'6','-repeat','0']);for(const hit of result.hits||[]){if(db.SourceIDs.includes(hit.source_id)&&allowed.has(hit.source_id))retain({ID:hit.source_id,Path:hit.path,Title:hit.title,Text:hit.text,Score:1-hit.distance})}}}
 hits.sort((a,b)=>b.Score-a.Score);const unique=new Set();const selected=hits.filter(hit=>{const key=hit.ID+'\0'+hit.Path+'\0'+hash(hit.Text);if(unique.has(key))return false;unique.add(key);return true}).slice(0,6);emit({Stage:'query',Hits:selected,CoveredIDs:covered,Complete:true});
}
async function main(){
 if(process.argv.length!==4||process.argv[2]!=='--request')throw Error('Expected --request JSONfile');
 const file=process.argv[3];const st=await fs.stat(file);if(st.size>1024*1024)throw Error('Request too large');request=JSON.parse(await fs.readFile(file,'utf8'));
 if(request.EmbeddingRunner!==undefined&&(typeof request.EmbeddingRunner!=='string'||!path.isAbsolute(request.EmbeddingRunner)))throw Error('Invalid embedding fallback runner');
 if(!['index','query'].includes(request.Operation)||!Array.isArray(request.Sources)||request.Sources.length>2000||!path.isAbsolute(request.DBDir)||!path.isAbsolute(request.Helper)||!path.isAbsolute(request.ModelRoot))throw Error('Invalid worker request');if(request.Operation==='query'&&(typeof request.Query!=='string'||!request.Query.trim()||request.Query.length>4096))throw Error('Invalid query');
 if(request.Model===E5_MODEL){if(request.Dimensions!==E5_DIMENSIONS||!path.isAbsolute(request.E5ModelRoot||'')||!path.isAbsolute(request.E5RuntimeRoot||''))throw Error('Invalid E5 worker request');identity=E5_IDENTITY;dimensions=E5_DIMENSIONS;e5Metrics=e5Performance({emit});e5=new E5Embedding({modelRoot:request.E5ModelRoot,runtimeRoot:request.E5RuntimeRoot,signal:controller.signal,onDiagnostic:values=>e5Metrics.resources(values)})}else if(request.Model!==undefined&&request.Model!==''&&request.Model!==model||request.Dimensions!==undefined&&request.Dimensions!==0&&request.Dimensions!==768)throw Error('Invalid embedding model');
 workdir=await fs.mkdtemp(path.join(os.tmpdir(),'carryon-embedding-'));if(request.Operation==='index')await fs.mkdir(request.DBDir,{recursive:true});
 if(request.Operation==='index'){for(const source of request.Sources)await indexSource(source);emit({Stage:'complete',Complete:true})}else await querySources();
}
// Windows has no POSIX interrupt signal. Wait for the launcher's job fence and
// abort on stdin EOF so every exit path can checkpoint and release the model.
async function waitForJob(){
 if(process.platform!=='win32'||process.env.CARRYON_INDEX_JOB!=='1')return;
 await new Promise((resolve,reject)=>{
  process.stdin.once('error',reject);
  process.stdin.once('end',()=>{cancel();reject(Error('Launcher closed'))});
  process.stdin.once('data',()=>resolve());
 });
}
try{await waitForJob();await main()}catch(error){if(stopping||error.name==='AbortError'){emit({Stage:'stopped',Complete:false});process.exitCode=0}else{emit({Stage:'error',Error:String(error.message).slice(0,512),Complete:false});process.exitCode=1}}finally{if(process.platform==="win32")process.stdin.destroy();try{await stopOllama()}finally{try{if(fallbackRunner)await fallbackRunner.stop();if(e5)await e5.close()}finally{fallbackPerformance?.finish();e5Metrics?.finish();if(workdir)await fs.rm(workdir,{recursive:true,force:true})}}}
