# Broncode van de native AI-indexeer-runtime

Dit is de reproduceerbare **toolbroncode** naast de launcher. Geen Docker, geïnstalleerde runtimebinaries, modelbestanden, caches of node_modules zijn in dit pakket opgenomen. De geteste uitgebrachte runtime blijft ongewijzigd; `runtime-manifest.json` is uitsluitend een provenancekopie van die release, geen manifest van deze bronmap.

## Inhoud en identiteit

- `worker.mjs`: exact de bevroren geteste workerbytes.
- `extractor.mjs`: exact de bijbehorende bevroren gebundelde JavaScript-extractor; voor vergelijking met de geïnstalleerde release.
- `original-nomad/`: ongewijzigde relevante TypeScriptbronnen van Project NOMAD commit `893c8034cf9760e0cc477cff8019969359108315`.
- `build-extractor.mjs` en `extractor-entry.mjs`: dezelfde bundelbewerking met uitsluitend lokale/relatieve bronpaden en normale npm-pakketresolutie. Adonis-loggen en BullMQ-foutklasse hebben expliciete kleine platformadapters; extractie, HTML-selectie, sectiededupe en Chonkie worden niet herschreven.
- `package.json`: werkelijk gebruikte directe versies exact vastgezet. `package-lock.json`: relevante dependencyclosure met integriteitsmetadata uit de bestaande oorspronkelijke lockfile; geen nieuwe resolver/download uitgevoerd.
- `sqlite-rag/`: volledige eigen Go-helperbron, tests, VFS en sqlite-vec C/headers, driver- en MIT-licentie en native buildscript. Geen gecompileerde helper of runtimefolder.
- `licenses/`, `PROVENANCE.json`, `SOURCE-PROVENANCE.json`: herkomst, licenties, hashes en expliciete platformafwijkingen.

Vastgezette npm-versies: esbuild 0.25.12, @chonkiejs/core 0.0.7, cheerio 1.2.0, @openzim/libzim 4.7.0. Node 22.x is de geteste toolchain. De lockfile is een bronvastlegging; vóór een andere platformrelease opnieuw een echte schone/offline build en runtimeproef uitvoeren.

## Opnieuw bouwen

Werk in een aparte kopie van deze map, zodat een rebuild de bevroren vergelijkingsbestanden niet overschrijft. Gebruik bestaande offline npm-/Go-caches of vooraf voorbereide dependencies. Bij ontbrekende dependencies niet stil tijdens launcherstart downloaden.

1. Maak dependencies beschikbaar overeenkomstig de lockfile. Bijvoorbeeld `npm ci --offline --ignore-scripts` wanneer de benodigde pakketten al lokaal gecachet zijn. Dit commando is voor de broneigenaar en is bij deze bronovername niet uitgevoerd. `--ignore-scripts` voorkomt ongecontroleerde installhooks; libzim/esbuild-nativeonderdelen moeten apart uit de bestaande platformtoolchain beschikbaar zijn.
2. `npm run build:extractor` schrijft de extractor en zijn buildmetafile. Er is geen Adonis-appboot, queueworker, Dockerdaemon of modelsessie nodig. Esbuild-commentaar/bronpadnotatie kan bij een gewijzigde bronlocatie andere bytes opleveren; vergelijk functionaliteit én de originele helperhashes. Noem dit niet automatisch een bit-identieke releasebuild.
3. Voor de native SQLite-helper: `cd sqlite-rag`, `go test ./...`, daarna `./build-native.sh darwin-arm64` op een geschikte native host. Het script gebruikt bestaande compilers en `GOPROXY=off`; er wordt geen toolchain opgehaald. Stel zo nodig een schrijfbare taakgebonden GOCACHE in; wijzig HOME niet. Andere targets staan in BUILD-MATRIX.md en zijn geen impliciet geverifieerde nieuwe platformrelease.
4. Bereid libzim-nativebinding plus dylib/so/dll voor de doelarchitectuur voor vanuit de bestaande upstreambron/buildomgeving. De worker importeert die via @openzim/libzim; alleen JavaScriptbundelen produceert geen native libzim.
5. Stel een aparte runtimebundel samen met Node, worker, extractor, libzim-binding/dependencies, SQLite-helper en passende private Ollama-runtime/licenties. Gebruik het bestaande geverifieerde Nomic-model; geen modeldownload als deel van een vraag of rebuild. Maak **een nieuw** release-manifest, test relocatie/index/cancel/resume/query en pin pas daarna de nieuwe manifesthash in de launcher.

De bevroren releasehashen staan in SOURCE-PROVENANCE.json. Bij deze bronovername zijn de worker-/extractorbytes vergeleken met de runtime en zijn geen modellen gestart, USB-bestanden gewijzigd of nieuwe pakketten gedownload.
