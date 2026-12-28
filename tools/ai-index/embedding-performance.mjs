// Only fixed capability names and bounded numbers leave the private worker.
const variants=new Set(['x64','sse42','sandybridge','ivybridge','haswell','skylakex','cascadelake','cooperlake','cannonlake','icelake','alderlake','sapphirerapids','piledriver','zen4']);
const bounded=(value,max=1e12)=>Number.isFinite(value)&&value>=0?Math.min(max,Math.round(value)):0;
export function embeddingCapabilities(){
 let pending='';const values={};
 function line(text){
  const backend=text.match(/loaded CPU backend from [^\n]*[\\/]?(?:lib)?ggml-cpu-([a-z0-9]+)\.(?:so|dll)/i)?.[1]?.toLowerCase();if(variants.has(backend))values.Backend=backend;
  if(/(?:system_info:|CPU\s*:)/.test(text))for(const key of ['AVX2','FMA','BLAS']){const match=text.match(new RegExp('(?:^|[\\s|:])'+key+'\\s*=\\s*([01])(?:\\b)'));if(match)values[key]=match[1]==='1'}
  if(/loaded BLAS backend from /i.test(text))values.BLAS=true;
  const threads=text.match(/\bn_threads\s*=\s*(\d+)\b/);if(/(?:system_info:|llama threadpool init,)/.test(text)&&threads&&Number(threads[1])>0&&Number(threads[1])<=4096)values.Threads=Number(threads[1]);
  const context=text.match(/\bn_ctx_slot\s*=\s*(\d+)\b/);if(/load_model:/.test(text)&&context&&Number(context[1])>0&&Number(context[1])<=1e7)values.Context=Number(context[1]);
 }
 return {push(chunk){pending+=String(chunk).replace(/\u001b\[[0-?]*[ -/]*[@-~]/g,'');const lines=pending.split('\n');pending=lines.pop().slice(-4096);for(const row of lines)line(row.slice(-4096))},snapshot(){if(pending)line(pending);return {...values}}};
}
export function embeddingPerformance({emit,now=()=>performance.now(),interval=60000}){
 const totals={Engine:'llama-cpu',EmbeddingMS:0,CommitMS:0,Batches:0,Passages:0};let last=now(),dirty=false,finished=false,seen=false;
 function flush(final=false){if(finished||(!dirty&&!final)||(final&&!seen))return;if(!final&&now()-last<interval)return;emit({Stage:'prepare',Diagnostic:'embedding-performance',Performance:{...totals}});last=now();dirty=false;if(final)finished=true}
 return {embedding(ms,passages,successful=true){totals.EmbeddingMS=bounded(totals.EmbeddingMS+bounded(ms));if(successful){totals.Batches=bounded(totals.Batches+1);totals.Passages=bounded(totals.Passages+bounded(passages,2000))}dirty=true;seen=true;flush()},commit(ms){totals.CommitMS=bounded(totals.CommitMS+bounded(ms));dirty=true;seen=true;flush()},finish(){flush(true)}};
}
