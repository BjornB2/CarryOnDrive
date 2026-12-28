# Metadata-only extractplannen

Vanuit de projectroot: python3 tools/maps/extracts/generate.py --output /private/tmp/cod-map-extracts/mapdata. Python3 met Shapely vereist. COD_EXTRACT_WORK bepaalt de tijdelijke metadata-cache (standaard /private/tmp/cod-map-extracts). --country AND beperkt de proef tot één land.

De generator weigert iedere request in het tilepayload-bereik. Alleen bronheader, directories en metadata worden gelezen. Bron, ETag en geografie zijn gepind. countries.geojson is de reeds gebruikte Natural Earth-bron (publiek domein); country-codes.json kiest de39 extra landen. Geen kaartinhoud wordt gegenereerd/geïnstalleerd vóór een gebruikerskeuze.

Uitvoer: extract-catalog.json en gzipplannen, ExtractID=SHA256 van exacte ruwe JSON. Controleer alle plannen met COD_EXTRACT_PLAN_DIR=<output>/extracts en go test ./internal/library -run TestExtractGeneratedPlans -v. Herbouw nooit plannen tegen een gewijzigde bron zonder expliciete bronpin- en catalogusreview.

Beschrijving, integriteitsmodel, testbewijs en geografische grenzen: KAARTVARIANTEN.md in de projectroot en eu-expansion/map-extracts in de werkmap.
