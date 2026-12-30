// Buffer only uncommitted chunks. The existing helper atomically stores all
// rows, completed-section hashes and the v1 cursor in the same transaction.
// No vector, chunk or checkpoint identity changes are introduced here.
export class IndexBatch {
 constructor({embed,commit,check=()=>{},committed=()=>{},maxRows=8,maxEntries=128}) {
  Object.assign(this,{embed,commit,check,committed,maxRows,maxEntries});
  this.rows=[];this.sections=new Set();this.entries=0;this.state=null;
 }
 hasSection(hash){return this.sections.has(hash)}
 remember(state,sections,entries){
  this.state={...state};for(const hash of sections)this.sections.add(hash);this.entries+=entries;
 }
 async add(row,state,sections=[],entries=0){
  this.check();this.rows.push(row);this.remember(state,sections,entries);
  if(this.rows.length>=this.maxRows||this.entries>=this.maxEntries)await this.flush();
 }
 async advance(state,sections=[],entries=1){
  this.check();this.remember(state,sections,entries);
  if(this.entries>=this.maxEntries)await this.flush();
 }
 async flush(state){
  if(state)this.remember(state,[],0);
  if(!this.state)return;
  this.check();const checkpoint={...this.state,section_hashes:[...this.sections]};
  let rows=this.rows;
  if(rows.length){
   const vectors=await this.embed(rows.map(row=>row.text),rows);this.check();
   if(!Array.isArray(vectors)||vectors.length!==rows.length)throw Error('Embedding batch length differs');
   rows=rows.map((row,i)=>({...row,embedding:vectors[i]}));
  }
  this.check();const result=await this.commit(rows,checkpoint);
  // Cancellation during an atomic commit may still have durably completed it.
  // Always report that returned checkpoint; do not make an uncommitted claim.
  this.rows=[];this.sections.clear();this.entries=0;this.state=null;
  this.committed(result.state);
 }
}
