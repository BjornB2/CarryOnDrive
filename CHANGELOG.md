# Changelog

## 1.0.7

- E5 indexing runtimes are included in the platform launchers.
- The shared E5 model downloads directly from its maker and works across supported operating systems.
- Windows prerequisites can be prepared from Microsoft for later explicit offline installation.
- Indexing adapts to available CPU and RAM; existing indexes and progress remain usable.
- App-update notifications offer a persistent **Skip this version** choice.
- Adds bounded diagnostics for indexing performance.

Close the app and replace the launchers to update. **Keep `CarryOnData`.**

## 1.0.6

This release improves offline AI indexing and makes supported firmware updates downloadable through CarryOnDrive's normal queue. Existing downloaded material and indexes are kept.

### AI indexing without losing your existing work

- **New sources use multilingual E5-small.** The quantized embedding model runs locally on the CPU, with one worker, two threads and a bounded memory budget intended for computers with **8 GB total RAM**. The chat model remains a separate choice.
- **Existing Nomic indexes remain usable.** Updating the app does not reset them or force a full reindex. Existing partial Nomic jobs can resume with their original model and checkpoints.
- **Reindex only what you choose.** In AI index, select existing sources to rebuild with E5-small. You can filter by language, start with non-English material and leave working English indexes alone. Your old index remains available while its replacement is incomplete; the source documents do not need downloading again.
- **AI components stay optional download choices.** E5-small's shared model and platform runtime add-ons are downloaded only after your selection. A fresh installation still contains no books, maps or models.

### Less waiting and clearer progress

- Avoids redundant search-metadata inference and repeated preparation of verified runtime/model files.
- Uses bounded index batches while preserving atomic checkpoints, cancellation and resume behavior.
- Shows the actual indexing queue and keeps estimates tied to the current computer and embedding model, with days as the largest time unit.
- Existing E5 rebuilds appear checked with their queued/running/paused status, separately from newly selected sources. Already queued IDs are not submitted again; failed jobs remain retryable.
- The E5 explanation and “Why index?” panel can each be dismissed persistently. Hiding an explanation keeps the queue and reindex controls available.

### Real firmware update downloads

- Eligible GitHub firmware updates are offered through the normal download queue, rather than only as a notification about a newer release. Only validated matching assets become download choices; unmatched upstream releases remain informational.
- **MeshCore and Meshtastic updates stay complete packages.** New matching GitHub firmware releases produce a package update with the pinned flasher, clients and Android app retained. MeshCore checks companion, repeater and room-server releases separately. The local flasher shows generation-specific firmware indexes; the preceding working package stays available if installation fails.
- Package recipes, checksums and known hardware families are validated before an offer is made. Firmware from unknown devices or incompatible/incomplete releases is not silently substituted. Downloading and flashing remain separate actions.
- **WadaMesh updates as one package:** one “Update package” action queues the available updates for the files you already have. Components remain inspectable in a collapsed list. Existing queued/completed files are skipped, and temporary workspace is counted once for serial downloads.
- Refreshes missing firmware offers even when an older release notification was cached recently, so a saved notice does not hide an available download.
- Downloads remain explicit user actions. Fetching an update does not execute software or flash a device.

### Updating

Close CarryOnDrive, extract the new ZIP and replace the launcher files. **Keep `CarryOnData`**: it contains your material, models, preferences and indexes. For a drive used between computers, keep all four launchers together and open the one matching the current computer.

The recommended ZIP contains the four launchers and one English `README.txt`. Each platform ZIP contains its launcher and the same README. The source archive is separate. Use a fast SSD or a suitable USB 3.x drive; exFAT is useful when sharing a USB drive between macOS, Windows and Linux. Formatting is not part of an app update and erases existing files.

### Validation and limits

- The E5 worker and index compatibility were exercised on Apple Silicon; Intel Mac process checks used Rosetta. Isolated E5 tests used a 24 GB Mac. **This is not a physical 8 GB Windows/Linux hardware certification.** Browser use, selected chat models, source size and storage speed still affect the full application.
- The new build has not repeated the earlier physical Windows/Linux acceptance rounds. Cross-builds, browser fixtures, native container checks and physical hardware results are distinguished in the test records.
- Existing Nomic model bytes, vector identity and legacy runtime pins are unchanged. E5 uses a separate index namespace; vectors from the two models are not mixed. Optional rebuilding needs additional disk space while the previous index is retained.
- The Mac launcher is not Apple-notarized. Windows can offer Microsoft's verified Visual C++ installer when required; installation needs your approval.
- AI output can be wrong. Check the original sources. Firmware compatibility and flashing remain separate user decisions.
