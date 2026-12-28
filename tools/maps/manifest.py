from pathlib import Path
import json
src=Path("out/maps/parts")
dst=Path("internal/library/mapdata")
dst.mkdir(exist_ok=True)
packages=[]
for k,area,nl,en in [('nld','NLD','Nederland','Netherlands'),('bel','BEL','België','Belgium'),('deu','DEU','Duitsland','Germany'),('border','REG','Maastricht · Luik · Aken','Maastricht · Liège · Aachen'),('world','WLD','Wereldbasis','World overview')]:
 for z in ([6] if k=='world' else [12,14,15]):
  key=k+str(z)
  if not (src/(key+'.sha')).exists():continue
  for ext in ['.json','.head']:(dst/(key+ext)).write_bytes((src/(key+ext)).read_bytes())
  level={6:"world",12:"compact",14:"standard",15:"full"}[z]
  size=(dst/(key+'.head')).stat().st_size+sum(n for _,n in json.loads((dst/(key+'.json')).read_bytes()))
  packages.append(dict(ID='map-'+key,Kind='map',Category='maps',Publisher='Protomaps',Version='20261222',Language='mul',License='OpenStreetMap · ODbL 1.0',URL='https://build.protomaps.com/20261222.pmtiles',NL=nl,EN=en,Country=area,Size=size,Digest=(src/(key+'.sha')).read_text(),Purpose=level,DescriptionNL='Offline kaart tot zoom '+str(z),DescriptionEN='Offline map to zoom '+str(z)))
(dst/'catalog.json').write_text(json.dumps(packages,indent=2,ensure_ascii=False)+'\n')
print(len(packages))
