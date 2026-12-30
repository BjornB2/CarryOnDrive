package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
)

const e5IndexIdentity = "multilingual-e5-small:int8@dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88;tokenizer-0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39;tokenizers-js0.3.0;nomad893c8034;character3000-overlap300;token512-overlap32-maxwindow;doc-passage-query-query;mean-l2;384"

// A successful transaction contains both vectors and its resume cursor.
// This native platform adapter preserves import/query/bench behavior.
func indexStatus(p, hashesFile string) (map[string]any, error) {
	out := map[string]any{"exists": false, "rows": 0, "metadata": map[string]string{}, "seen_section_hashes": []string{}}
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	db, err := openDB(p, true)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT key,value FROM metadata`)
	if err != nil {
		return nil, err
	}
	meta := map[string]string{}
	for rows.Next() {
		var k, v string
		if err = rows.Scan(&k, &v); err != nil {
			rows.Close()
			return nil, err
		}
		meta[k] = v
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM chunks`).Scan(&count); err != nil {
		return nil, err
	}
	out["exists"] = true
	out["rows"] = count
	out["metadata"] = meta
	if raw := meta["state"]; raw != "" {
		var state map[string]any
		if err = json.Unmarshal([]byte(raw), &state); err != nil {
			return nil, err
		}
		out["state"] = state
	}
	if hashesFile != "" {
		raw, e := os.ReadFile(hashesFile)
		if e != nil {
			return nil, e
		}
		if len(raw) > 8<<20 {
			return nil, errors.New("hash query too large")
		}
		var hashes []string
		if e = json.Unmarshal(raw, &hashes); e != nil {
			return nil, e
		}
		if len(hashes) > 50000 {
			return nil, errors.New("too many section hashes")
		}
		seen := []string{}
		for _, hash := range hashes {
			var found string
			e = db.QueryRow(`SELECT hash FROM sections WHERE hash=?`, hash).Scan(&found)
			if e == nil {
				seen = append(seen, found)
			} else if e != sql.ErrNoRows {
				return nil, e
			}
		}
		out["seen_section_hashes"] = seen
	}
	return out, nil
}

func upsertRows(p, input, stateFile, model string, d int) (map[string]any, error) {
	// Legacy Nomic databases retain their original 768-dimensional identity.
	// The independently selected E5 index uses its own 384-dimensional table;
	// never accept a bare dimension change for an arbitrary/legacy model.
	if (model == e5IndexIdentity && d != 384) || (model != e5IndexIdentity && d != 768) {
		return nil, errors.New("incremental index model/dimensions mismatch")
	}
	raw, err := os.ReadFile(stateFile)
	if err != nil {
		return nil, err
	}
	if len(raw) > 8<<20 {
		return nil, errors.New("checkpoint too large")
	}
	var state struct {
		Fingerprint   string   `json:"fingerprint"`
		SectionHashes []string `json:"section_hashes"`
	}
	if err = json.Unmarshal(raw, &state); err != nil {
		return nil, err
	}
	if state.Fingerprint == "" || model == "" {
		return nil, errors.New("fingerprint/model required")
	}
	var validHash = regexp.MustCompile(`^[0-9a-f]{40}$`)
	for _, hash := range state.SectionHashes {
		if !validHash.MatchString(hash) {
			return nil, errors.New("invalid section hash")
		}
	}
	db, err := openDB(p, false)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	_, err = db.Exec(`PRAGMA journal_mode=DELETE;PRAGMA synchronous=FULL;CREATE TABLE IF NOT EXISTS metadata(key TEXT PRIMARY KEY,value TEXT NOT NULL);CREATE TABLE IF NOT EXISTS chunks(rowid INTEGER PRIMARY KEY,id TEXT UNIQUE NOT NULL,source_id TEXT NOT NULL,path TEXT NOT NULL,title TEXT NOT NULL,text TEXT NOT NULL);CREATE TABLE IF NOT EXISTS sections(hash TEXT PRIMARY KEY);`)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(fmt.Sprintf(`CREATE VIRTUAL TABLE IF NOT EXISTS vectors USING vec0(embedding float[%d] distance_metric=cosine)`, d))
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for key, want := range map[string]string{"model": model, "dimensions": fmt.Sprint(d), "fingerprint": state.Fingerprint, "metric": "cosine", "format": "carryon-sqlite-vec-v1"} {
		var got string
		e := tx.QueryRow(`SELECT value FROM metadata WHERE key=?`, key).Scan(&got)
		if e == nil && got != want {
			return nil, fmt.Errorf("index identity mismatch: %s", key)
		} else if e != nil && e != sql.ErrNoRows {
			return nil, e
		}
		if _, e = tx.Exec(`INSERT OR IGNORE INTO metadata(key,value) VALUES(?,?)`, key, want); e != nil {
			return nil, e
		}
	}
	inserted := 0
	if input != "" {
		file, e := os.Open(input)
		if e != nil {
			return nil, e
		}
		defer file.Close()
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 65536), 16<<20)
		for scanner.Scan() {
			var c Chunk
			if e = json.Unmarshal(scanner.Bytes(), &c); e != nil {
				return nil, e
			}
			if c.ID == "" || c.SourceID == "" || c.Text == "" {
				return nil, errors.New("missing chunk identity/text")
			}
			b, e := blob(c.Embedding, d)
			if e != nil {
				return nil, e
			}
			result, e := tx.Exec(`INSERT OR IGNORE INTO chunks(id,source_id,path,title,text) VALUES(?,?,?,?,?)`, c.ID, c.SourceID, c.Path, c.Title, c.Text)
			if e != nil {
				return nil, e
			}
			added, e := result.RowsAffected()
			if e != nil {
				return nil, e
			}
			if added == 0 {
				continue
			}
			id, e := result.LastInsertId()
			if e != nil {
				return nil, e
			}
			if _, e = tx.Exec(`INSERT INTO vectors(rowid,embedding) VALUES(?,?)`, id, b); e != nil {
				return nil, e
			}
			inserted++
		}
		if e = scanner.Err(); e != nil {
			return nil, e
		}
	}
	for _, hash := range state.SectionHashes {
		if _, err = tx.Exec(`INSERT OR IGNORE INTO sections(hash) VALUES(?)`, hash); err != nil {
			return nil, err
		}
	}
	// section_hashes are an input delta, not an ever-growing status payload.
	var persisted map[string]any
	if err = json.Unmarshal(raw, &persisted); err != nil {
		return nil, err
	}
	delete(persisted, "section_hashes")
	checkpoint, err := json.Marshal(persisted)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`INSERT INTO metadata(key,value) VALUES('state',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(checkpoint)); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]any{"inserted": inserted, "state": persisted}, nil
}
