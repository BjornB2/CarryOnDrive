# Native SQLite RAG benchmark

Standalone prototype. No daemon dependencies, model downloads, embeddings, custom vector scan or retrieval heuristics. Stock sqlite-vec **v0.1.9** cosine KNN in native SQLite. The real embedding producer supplies JSONL; each unique row is stored once.

## Contract

`{"id":"unique chunk ID","source_id":"trusted archive ID","path":"original archive article path","title":"original title","text":"literal chunk","embedding":[1024 float numbers]}`

Use a JSON array or `{"embedding":[...]}` for the query file. The database records model identity and dimension. A different model must use a separate database even if its dimension matches. Chunk IDs are unique; no synthetic volume expansion.

## Run (Apple Silicon currently tested)

```
./sqlite-rag --mode bench --db /Volumes/CarryOn/Indexes/CarryOnAI/sqlite-rag-bench.sqlite --input data/chunks.jsonl --query data/query.json --model Qwen3-Embedding --dims 1024 --limit 10000
./sqlite-rag --mode query --db /absolute/existing.sqlite --query data/query.json
./sqlite-rag --mode serve --db /absolute/existing.sqlite --listen 127.0.0.1:16345
```

POST `/query` accepts `{embedding:float[],k:8}` and returns `{passages:[{id,source_id,path,title,text,distance}],query_ms}`. This is a bounded **loopback benchmark transport**, rejecting browser Origins. Product integration must use the existing launcher's authenticated/origin-checked route, not expose this port externally. No original documents or model text are modified.

Import refuses an existing file. SQLite DELETE journal and FULL synchronous commit make import duration include its durable transaction commit. It never writes an existing NOMAD image. Only the explicitly selected new database path is used.

Timings include SQL KNN plus original-text join/materialization. Repeated queries use the same actual query, never duplicate corpus rows. `first_query_ms`, `warm_query_ms`, and `reopened_query_ms` are file-backed measurements; **OS cache is uncontrolled and reopening is not a cold-device benchmark**. Tiny synthetic test fixtures check correctness only and are not performance evidence.

## Portable runtime

The Go executable statically compiles SQLite (mattn/go-sqlite3 v1.14.32) and unmodified stock sqlite-vec C v0.1.9. Only system runtime dylibs on Apple Silicon (`otool -L` verified). The same C/Go sources target Windows x64, Linux x64, Mac Intel and Mac ARM with native CGO toolchains per target. Those other targets are a build design, not tested binary claims. No WASM speed assumption.

## Provenance

- sqlite-vec C: https://raw.githubusercontent.com/asg017/sqlite-vec/v0.1.9/sqlite-vec.c (unmodified).
- Official header template: https://raw.githubusercontent.com/asg017/sqlite-vec/v0.1.9/sqlite-vec.h.tmpl ; only build-version placeholders substituted.
- License: upstream LICENSE-MIT in `vec/LICENSE-MIT`.
- Minimal registration glue calls SQLite sqlite3_auto_extension; no vector algorithm is implemented in Go. Official Go bindings currently bundle older v0.1.6 C, so this build pins stable v0.1.9 source directly.
- SQLite header: exact `sqlite3-binding.h` from pinned mattn/go-sqlite3 v1.14.32, renamed sqlite3.h for C inclusion. SQLite is public domain; Go driver license included separately.
- Source SHA-256 values in SHA256SUMS. Go module integrity in go.sum. Runtime test explicitly asserts `vec_version() == v0.1.9`.

## Exact SQLite driver source

The E5 helper uses **github.com/mattn/go-sqlite3 v1.14.32**, as pinned in
`go.mod` and `go.sum`. The driver source is not vendored in this directory.
Its exact original Go proxy `.info`, `.mod` and `.zip` files are retained in the
published [runtime corresponding-source archive](https://github.com/Bjornb2/CarryOnDrive/releases/download/v1.0.0-rc.1/CarryOnDrive-ai-runtime-corresponding-source.tar.gz)
(526,199,190 bytes; SHA-256
`50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`).

Paths under that bundle are
`go-proxy/github.com/mattn/go-sqlite3/@v/v1.14.32.{info,mod,zip}`.
The source ZIP itself is 2,748,068 bytes, SHA-256
`c70101000256656bc0b7286807cf177852c753a001a3aa3c55d5373575fb81aa`.
`DEPENDENCY-SOURCES.json` records the exact immutable proxy URLs, all three
file sizes/hashes and the retained distribution reference. This source reference
is part of the E5 source release and is additional to the bundled driver license;
it does not claim that the module source is vendored in the launcher ZIP.

## macOS exFAT compatibility

On Apple's exFAT FSKit volume the default POSIX VFS returned extended error **1032 / SQLITE_READONLY_DBMOVED** after the schema grew, despite a writable volume. SQLite's inode-change safety check is the trigger. Darwin builds now detect the filesystem using statfs and choose SQLite's built-in `unix-dotfile` VFS for exFAT only; every connection uses the same choice. This retains real locking, DELETE rollback journals and FULL synchronous commits. It never uses `nolock` or journal OFF. Other filesystems/platforms retain their standard VFS. The standard dotfile VFS can leave a stale `.lock` directory after a process crash; recovery must establish that no process owns the database before removing a stale lock, never automatically delete live locks. Do not mix other tools using POSIX locks with an open dotfile-VFS database.

Primary references: https://www.sqlite.org/vfs.html and https://www.sqlite.org/rescode.html#readonly_dbmoved . Actual USB measurements use fresh `sqlite-rag-dotfile-*` files; the earlier failed files remain untouched.
