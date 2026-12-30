#!/usr/bin/env python3
"""Build pinned E5 add-ons; --fetch explicitly permits pinned input downloads.

No npm install scripts run. Existing indexer inputs are never changed.
Output remains local and Published=false pending a separate publication step.
"""
import argparse, hashlib, json, os, shutil, stat, tarfile, urllib.request, zipfile
from pathlib import Path, PurePosixPath

HERE = Path(__file__).resolve().parent
TARGETS = {'darwin-arm64': ('darwin','arm64','1.31.1'), 'darwin-amd64': ('darwin','x64','1.23.2'),
           'linux-amd64': ('linux','x64','1.31.1'), 'linux-arm64': ('linux','arm64','1.31.1'),
           'windows-amd64': ('win32','x64','1.31.1')}

def sha(path):
    with path.open('rb') as stream: return hashlib.file_digest(stream,'sha256').hexdigest()

def verify(path, item):
    if path.is_symlink() or not path.is_file() or path.stat().st_size != item['Size'] or sha(path) != item['SHA256']:
        raise ValueError('Input differs from pin: '+item['Key'])

def cached(cache, item, fetch):
    path=cache/item['Key']
    if not path.exists():
        if not fetch: raise FileNotFoundError('Missing pinned input (use --fetch): '+item['Key'])
        path.parent.mkdir(parents=True,exist_ok=True); partial=path.with_name(path.name+'.download')
        try:
            with urllib.request.urlopen(item['URL'],timeout=120) as source, partial.open('xb') as dest:
                total=0
                while block:=source.read(1024*1024):
                    total+=len(block)
                    if total>item['Size']: raise ValueError('Input exceeds pinned size: '+item['Key'])
                    dest.write(block)
            verify(partial,item); os.replace(partial,path)
        finally: partial.unlink(missing_ok=True)
    verify(path,item); return path

def unpack_package(path,destination,native=None):
    with tarfile.open(path) as archive:
        for item in archive:
            name=PurePosixPath(item.name)
            if not name.parts or name.parts[0]!='package' or any(p in ('.','..') for p in name.parts) or name.is_absolute() or '\\' in item.name:
                raise ValueError('Unsafe npm archive entry')
            relative=PurePosixPath(*name.parts[1:])
            if item.isdir(): continue
            if not item.isfile(): raise ValueError('Non-regular npm archive entry')
            if relative.parts[0] in ('script','test','node_modules'): continue
            if relative.parts[0]=='bin':
                if native is None or relative.parts[:4]!=('bin','napi-v6',native[0],native[1]): continue
                if relative.name in ('DirectML.dll','dxcompiler.dll'): continue
            target=destination.joinpath(*relative.parts); target.parent.mkdir(parents=True,exist_ok=True)
            with archive.extractfile(item) as source,target.open('xb') as dest: shutil.copyfileobj(source,dest)
            target.chmod(0o644); os.utime(target,(item.mtime,item.mtime))

def write_json(path,value): path.write_text(json.dumps(value,indent=2)+'\n')

def package(root,out,package_id,target,tag,notice):
    root.joinpath('COD-DISTRIBUTION-NOTICES.txt').write_bytes(notice.encode('utf-8'))
    entries=[]
    for path in sorted(root.rglob('*')):
        if path.is_symlink(): raise ValueError('Output contains a symlink')
        if path.is_file() and path.name!='COD-DISTRIBUTION-NOTICES.txt':
            entries.append(dict(Path=path.relative_to(root).as_posix(),Size=path.stat().st_size,SHA256=sha(path)))
    write_json(root/'runtime-manifest.json',dict(Version=1,Files=entries))
    name='CarryOnDrive-'+('e5-small-model' if target=='all' else 'e5-runtime-'+target)+'.zip'; archive_path=out/name
    with zipfile.ZipFile(archive_path,'x',compression=zipfile.ZIP_DEFLATED,compresslevel=6) as archive:
        for path in sorted(root.rglob('*')):
            if not path.is_file(): continue
            info=zipfile.ZipInfo.from_file(path,path.relative_to(root).as_posix());info.create_system=3
            mode=0o755 if path.name.startswith('sqlite-rag') else 0o644
            info.external_attr=(stat.S_IFREG|mode)<<16;info.compress_type=zipfile.ZIP_DEFLATED
            with path.open('rb') as source,archive.open(info,'w',force_zip64=True) as dest: shutil.copyfileobj(source,dest,1024*1024)
    with zipfile.ZipFile(archive_path) as archive:
        if archive.testzip() is not None: raise ValueError('Invalid output ZIP')
    return dict(ID=package_id,Target=target,Platform=target,Filename=name,
                URL=f'https://github.com/Bjornb2/CarryOnDrive/releases/download/{tag}/{name}',
                SourceURL=f'https://github.com/Bjornb2/CarryOnDrive/releases/download/{tag}/CarryOnDrive-source-{tag}.tar.gz',
                Size=archive_path.stat().st_size,SHA256=sha(archive_path),
                UnpackedSize=sum(f.stat().st_size for f in root.rglob('*') if f.is_file()),
                ManifestSHA256=sha(root/'runtime-manifest.json'),FileCount=len(entries)+2,
                NoticeSize=len(notice.encode()),NoticeSHA256=hashlib.sha256(notice.encode()).hexdigest())

def model_notice(pins):
    """Keep the model card/credits intact and retain the linked E5 MIT text."""
    license_path=HERE/pins['ModelLicense']['Key']
    verify(license_path,pins['ModelLicense'])
    return ('Multilingual E5-small model by intfloat.\nRevision: '+pins['Revision']+'\n'
            'License declared by upstream model card: MIT. Original README.md is retained.\n'
            'Source: https://huggingface.co/intfloat/multilingual-e5-small/tree/'+pins['Revision']+'\n'
            'Official quantized ONNX weights retained byte-for-byte, with tokenizer/configuration.\n'
            '384 dimensions; query: and passage: prefixes; masked mean pooling and L2 normalization.\n'
            '\nFull MIT license from the E5 project repository linked by the original model card:\n'
            +pins['ModelLicense']['URL']+'\n'
            'The original model card retains all model authors, contributors, credits and citations.\n'
            'The copyright line below is reproduced verbatim from that upstream license;\n'
            'CarryOnDrive adds no copyright ownership claim for the model.\n\n'
            +license_path.read_bytes().decode('utf-8'))

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--cache',type=Path,required=True);parser.add_argument('--out',type=Path,required=True)
    parser.add_argument('--tag',required=True);parser.add_argument('--fetch',action='store_true')
    parser.add_argument('--helpers',type=Path,required=True,help='Fresh sqlite-rag-{target}[.exe] helper directory')
    args=parser.parse_args()
    if any(c in args.tag for c in '/\\?#') or not args.tag: raise ValueError('Invalid release tag')
    if args.out.exists(): raise ValueError('Refusing to overwrite an existing output directory')
    pins=json.loads((HERE/'e5-upstream-pins.json').read_text())
    inputs={i['Key']:cached(args.cache,i,args.fetch) for i in pins['Dependencies']+pins['ModelFiles']}
    args.out.mkdir(parents=True);stage=args.out/'stage';stage.mkdir();records=[]
    for target,(system,arch,version) in TARGETS.items():
        root=stage/('e5-runtime-'+target);root.mkdir()
        write_json(root/'package.json',dict(name='carryondrive-e5-runtime',private=True,version='1.0.0',dependencies={'onnxruntime-node':version,'onnxruntime-common':version,'@huggingface/tokenizers':'0.3.0'}))
        for package_name in ('onnxruntime-node','onnxruntime-common','@huggingface/tokenizers'):
            key='tokenizers.tgz' if package_name.startswith('@') else package_name+('' if version=='1.31.1' else '-'+version)+'.tgz'
            unpack_package(inputs[key],root/'node_modules'/package_name,(system,arch) if package_name=='onnxruntime-node' else None)
        binding=root/'node_modules/onnxruntime-node/bin/napi-v6'/system/arch/'onnxruntime_binding.node'
        if not binding.is_file(): raise ValueError('Missing native CPU binding: '+target)
        licenses=root/'licenses';licenses.mkdir()
        for filename in ('LICENSE','ThirdPartyNotices.txt'): shutil.copyfile(inputs['onnxruntime-'+version+'-'+filename],licenses/('onnxruntime-'+filename))
        shutil.copyfile(root/'node_modules/@huggingface/tokenizers/LICENSE',licenses/'tokenizers-Apache-2.0.txt')
        shutil.copyfile(HERE.parent.parent/'LICENSE',licenses/'CarryOnDrive-GPL-3.0.txt')
        for filename in ('SQLITE-DRIVER-LICENSE','vec/LICENSE-MIT'):
            shutil.copyfile(HERE/'sqlite-rag'/filename,licenses/('sqlite-'+Path(filename).name))
        suffix='.exe' if system=='win32' else '';helper=args.helpers/('sqlite-rag-'+target+suffix)
        if helper.is_symlink() or not helper.is_file(): raise ValueError('Missing compiled helper: '+target)
        shutil.copy2(helper,root/('sqlite-rag'+suffix))
        write_json(root/'PROVENANCE.json',dict(Version=1,Target=target,ONNXRuntime=version,Tokenizer='@huggingface/tokenizers@0.3.0',Provider='cpu',InstallerScriptsExecuted=False,GPUFilesIncluded=False,
                   Adaptations=['Package binaries restricted to this platform; optional DirectML/dxcompiler and installation scripts omitted.'],UpstreamPins=pins['Dependencies']))
        notice=('CarryOnDrive E5-small CPU runtime add-on.\n\nONNX Runtime '+version+': Microsoft Corporation, MIT; full license and third-party notices in licenses/.\n'
                '@huggingface/tokenizers 0.3.0: Hugging Face, Apache-2.0; license in licenses/.\n'
                'SQLite helper: CarryOnDrive GPL-3.0-only, SQLite public domain, retained driver and sqlite-vec MIT notices in licenses/.\n'
                'No model weights or library contents. No package install scripts run at build or application startup. CPU provider only.\n'
                'Intel Mac uses 1.23.2 because official 1.31.1 npm distribution omits its native binary.\n'
                'Official sources and immutable input hashes: tools/ai-index/E5-SOURCES.md and e5-upstream-pins.json in the source release.\n')
        records.append(package(root,args.out,'ai-e5-runtime-'+target,target,args.tag,notice))
    root=stage/'e5-small-model';root.mkdir()
    for item in pins['ModelFiles']:
        path=root/item['Path'];path.parent.mkdir(parents=True,exist_ok=True);shutil.copy2(inputs[item['Key']],path)
    write_json(root/'PROVENANCE.json',dict(Model=pins['Model'],Revision=pins['Revision'],License='MIT',Files=pins['ModelFiles']))
    notice=model_notice(pins)
    records.append(package(root,args.out,'ai-e5-small-model','all',args.tag,notice))
    write_json(args.out/'ai-e5-downloads.json',dict(Version=1,Published=False,ReleaseTag=args.tag,Packages=records))
    args.out.joinpath('SHA256SUMS').write_text(''.join(f"{d['SHA256']}  {d['Filename']}\n" for d in records))
    print(json.dumps(dict(Status='PASS',Published=False,Packages=[{k:d[k] for k in ('ID','Size','SHA256')} for d in records]),indent=2))

if __name__=='__main__': main()
