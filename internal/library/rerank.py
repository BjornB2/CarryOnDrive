# Existing LangChain/SentenceTransformers cross-encoder; protocol glue only.
import sys,os,json,contextlib,functools
sys.path.insert(0,os.path.abspath('deps'))
with contextlib.redirect_stdout(sys.stderr):
 import torch
 from langchain_core.documents import Document
 from langchain.retrievers.document_compressors import CrossEncoderReranker
 from langchain_community.cross_encoders import HuggingFaceCrossEncoder
 torch.set_num_threads(2)
 model=HuggingFaceCrossEncoder(model_name=os.path.abspath('model'),model_kwargs={'device':'cpu','local_files_only':True,'max_length':512})
 model.client.predict=functools.partial(model.client.predict,batch_size=2,show_progress_bar=False)
for line in sys.stdin:
 request=json.loads(line)
 with contextlib.redirect_stdout(sys.stderr):
  ranker=CrossEncoderReranker(model=model,top_n=request['TopN'])
  docs=[Document(page_content=text,metadata={'index':index}) for index,text in enumerate(request['Texts'])]
  selected=ranker.compress_documents(docs,request['Query'])
 print(json.dumps({'Indices':[doc.metadata['index'] for doc in selected]}),file=sys.__stdout__,flush=True)
 del request,docs,selected,line
