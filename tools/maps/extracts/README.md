# Metadata-only extract plans

Run from the project root: `python3 tools/maps/extracts/generate.py --output internal/library/mapdata`. Python 3 and Shapely are required. `COD_EXTRACT_WORK` selects the source-isolated temporary metadata cache; its default is `/private/tmp/cod-map-stable-20260811`. `--country AND` limits a trial to one country; `--country WLD` selects the coarse world overview.

The source is explicitly pinned to the retained, superseded Protomaps patch 4.15.1 final build, `20260811.pmtiles`, ETag `"e4343a15fa4bf60f81112ba7784a3f73-512"`, size 137295889397 bytes. The official build register is https://build-metadata.protomaps.dev/builds.json. Rolling daily builds of the active patch are unsuitable durable download sources: older daily builds can be deleted. Do not advance this pin to an active rolling build. Review retention status, header, ETag, size and directory layout together before any future source change.

Every request is bounded to the header, directory or metadata regions. Requests intersecting tile payload `[16384,136944963595)` are refused. The cache is isolated by source date and never reads the older extract cache. No map tiles are downloaded, generated or installed before a user chooses a download.

Output is `stable-catalog.json` with 42 countries at zoom 12/14/15 and the world at zoom 6 (127 entries), plus content-addressed gzip plans. ExtractID is SHA-256 of exact raw JSON. Existing plans are retained. The original 39-country geography rules remain, including European windows for Russia and Turkey, Cyprus and Crimea handling; Netherlands, Belgium and Germany use the same European geometry procedure. Natural Earth geometry is public domain.

Validate with `COD_EXTRACT_PLAN_DIR=<output>/extracts go test ./internal/library -run TestExtractGeneratedPlans -v`. Review source identity and catalog before activation. A plan identity authenticates the extraction instructions, not a publisher checksum of the eventual generated map.
