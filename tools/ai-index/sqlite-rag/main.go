package main

import (
	"bufio"
	vec "carryon/sqlite-rag/vec"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	sqlite3 "github.com/mattn/go-sqlite3"
	"math"
	"os"
	"time"
)

type Chunk struct {
	ID        string    `json:"id"`
	SourceID  string    `json:"source_id"`
	Path      string    `json:"path"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Embedding []float32 `json:"embedding"`
}
type Hit struct {
	ID       string  `json:"id"`
	SourceID string  `json:"source_id"`
	Path     string  `json:"path"`
	Title    string  `json:"title"`
	Text     string  `json:"text"`
	Distance float64 `json:"distance"`
}

func blob(v []float32, d int) ([]byte, error) {
	if len(v) != d {
		return nil, fmt.Errorf("dimension %d != %d", len(v), d)
	}
	b := make([]byte, 4*d)
	for i, x := range v {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return nil, errors.New("nonfinite vector")
		}
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(x))
	}
	return b, nil
}
func openDB(p string, ro bool) (*sql.DB, error) {
	dsn, e := sqliteDSN(p, ro)
	if e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlite3", dsn)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	return db, db.Ping()
}
func importRows(p, in, model string, d, limit int) (int, time.Duration, error) {
	if _, e := os.Stat(p); e == nil {
		return 0, 0, errors.New("refusing existing database")
	}
	f, e := os.Open(in)
	if e != nil {
		return 0, 0, e
	}
	defer f.Close()
	db, e := openDB(p, false)
	if e != nil {
		return 0, 0, e
	}
	defer db.Close()
	t := time.Now()
	_, e = db.Exec(`PRAGMA journal_mode=DELETE;PRAGMA synchronous=FULL;CREATE TABLE metadata(key TEXT PRIMARY KEY,value TEXT NOT NULL);CREATE TABLE chunks(rowid INTEGER PRIMARY KEY,id TEXT UNIQUE NOT NULL,source_id TEXT NOT NULL,path TEXT NOT NULL,title TEXT NOT NULL,text TEXT NOT NULL);`)
	if e != nil {
		return 0, 0, e
	}
	_, e = db.Exec(fmt.Sprintf(`CREATE VIRTUAL TABLE vectors USING vec0(embedding float[%d] distance_metric=cosine)`, d))
	if e != nil {
		return 0, 0, e
	}
	tx, e := db.Begin()
	if e != nil {
		return 0, 0, e
	}
	defer tx.Rollback()
	for k, v := range map[string]string{"model": model, "dimensions": fmt.Sprint(d), "metric": "cosine", "format": "carryon-sqlite-vec-v1"} {
		if _, e = tx.Exec(`INSERT INTO metadata VALUES(?,?)`, k, v); e != nil {
			return 0, 0, e
		}
	}
	cs, e := tx.Prepare(`INSERT INTO chunks(id,source_id,path,title,text) VALUES(?,?,?,?,?)`)
	if e != nil {
		return 0, 0, e
	}
	defer cs.Close()
	vs, e := tx.Prepare(`INSERT INTO vectors(rowid,embedding) VALUES(?,?)`)
	if e != nil {
		return 0, 0, e
	}
	defer vs.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 65536), 16<<20)
	n := 0
	for s.Scan() {
		if limit > 0 && n >= limit {
			break
		}
		var c Chunk
		if e = json.Unmarshal(s.Bytes(), &c); e != nil {
			return n, 0, e
		}
		if c.ID == "" || c.SourceID == "" || c.Text == "" {
			return n, 0, errors.New("missing identity/text")
		}
		b, e := blob(c.Embedding, d)
		if e != nil {
			return n, 0, e
		}
		r, e := cs.Exec(c.ID, c.SourceID, c.Path, c.Title, c.Text)
		if e != nil {
			return n, 0, e
		}
		id, _ := r.LastInsertId()
		if _, e = vs.Exec(id, b); e != nil {
			return n, 0, e
		}
		n++
	}
	if e = s.Err(); e != nil {
		return n, 0, e
	}
	if n == 0 {
		return 0, 0, errors.New("empty corpus")
	}
	if e = tx.Commit(); e != nil {
		return n, 0, e
	}
	return n, time.Since(t), nil
}
func query(db *sql.DB, v []float32, k int) ([]Hit, error) {
	var d int
	if e := db.QueryRow(`SELECT value FROM metadata WHERE key='dimensions'`).Scan(&d); e != nil {
		return nil, e
	}
	b, e := blob(v, d)
	if e != nil {
		return nil, e
	}
	if k < 1 || k > 100 {
		return nil, errors.New("k outside 1..100")
	}
	rs, e := db.Query(`SELECT c.id,c.source_id,c.path,c.title,c.text,v.distance FROM vectors v JOIN chunks c ON c.rowid=v.rowid WHERE v.embedding MATCH ? AND k=? ORDER BY v.distance`, b, k)
	if e != nil {
		return nil, e
	}
	defer rs.Close()
	out := []Hit{}
	for rs.Next() {
		var h Hit
		if e = rs.Scan(&h.ID, &h.SourceID, &h.Path, &h.Title, &h.Text, &h.Distance); e != nil {
			return nil, e
		}
		out = append(out, h)
	}
	return out, rs.Err()
}
func run() error {
	mode := flag.String("mode", "bench", "import/query/bench/serve/upsert/status/recover-status")
	p := flag.String("db", "", "SQLite file")
	in := flag.String("input", "", "corpus JSONL")
	checkpoint := flag.String("state", "", "atomic index checkpoint JSON")
	qf := flag.String("query", "", "JSON embedding array or object")
	model := flag.String("model", "Qwen3-Embedding", "model identity")
	d := flag.Int("dims", 1024, "dimensions")
	limit := flag.Int("limit", 0, "first N real rows")
	repeat := flag.Int("repeat", 20, "warm queries")
	k := flag.Int("k", 8, "neighbours")
	listen := flag.String("listen", "127.0.0.1:16345", "read-only loopback API")
	flag.Parse()
	if *p == "" || *d < 1 || *d > 65536 {
		return errors.New("db and valid dims required")
	}
	vec.Auto()
	if *mode == "upsert" || *mode == "status" || *mode == "recover-status" {
		if *mode == "recover-status" {
			if _, statErr := os.Stat(*p); statErr == nil {
				db, err := openDB(*p, false)
				if err != nil {
					return err
				}
				var count int
				err = db.QueryRow("SELECT count(*) FROM metadata").Scan(&count)
				_ = db.Close()
				if err != nil {
					return err
				}
			} else if !os.IsNotExist(statErr) {
				return statErr
			}
		}
		var result map[string]any
		var err error
		if *mode == "upsert" {
			result, err = upsertRows(*p, *in, *checkpoint, *model, *d)
		} else {
			result, err = indexStatus(*p, *in)
		}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	if *mode == "serve" {
		return serve(*p, *listen)
	}
	r := map[string]any{"database": *p, "cache_note": "File-backed; OS cache uncontrolled. Reopened connection is not cold-device measurement."}
	if *mode == "import" || *mode == "bench" {
		n, t, e := importRows(*p, *in, *model, *d, *limit)
		if e != nil {
			return e
		}
		r["rows"] = n
		r["durable_import_ms"] = float64(t.Microseconds()) / 1000
	}
	db, e := openDB(*p, true)
	if e != nil {
		return e
	}
	defer db.Close()
	var sv, vv string
	if e = db.QueryRow(`SELECT sqlite_version(),vec_version()`).Scan(&sv, &vv); e != nil {
		return e
	}
	r["sqlite_version"] = sv
	r["sqlite_vec_version"] = vv
	var n int
	db.QueryRow(`SELECT count(*) FROM chunks`).Scan(&n)
	r["rows"] = n
	if s, e := os.Stat(*p); e == nil {
		r["database_bytes"] = s.Size()
	}
	if *mode != "import" {
		raw, e := os.ReadFile(*qf)
		if e != nil {
			return e
		}
		var v []float32
		if e = json.Unmarshal(raw, &v); e != nil {
			var c Chunk
			if e = json.Unmarshal(raw, &c); e != nil {
				return e
			}
			v = c.Embedding
		}
		t := time.Now()
		h, e := query(db, v, *k)
		if e != nil {
			return e
		}
		r["first_query_ms"] = float64(time.Since(t).Microseconds()) / 1000
		r["hits"] = h
		times := []float64{}
		for i := 0; i < *repeat; i++ {
			t = time.Now()
			if _, e = query(db, v, *k); e != nil {
				return e
			}
			times = append(times, float64(time.Since(t).Microseconds())/1000)
		}
		r["warm_query_ms"] = times
		db.Close()
		db, e = openDB(*p, true)
		if e != nil {
			return e
		}
		defer db.Close()
		t = time.Now()
		if _, e = query(db, v, *k); e != nil {
			return e
		}
		r["reopened_query_ms"] = float64(time.Since(t).Microseconds()) / 1000
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		var se sqlite3.Error
		if errors.As(e, &se) {
			fmt.Fprintf(os.Stderr, "sqlite code=%d extended=%d system=%v\n", se.Code, se.ExtendedCode, se.SystemErrno)
		}
		os.Exit(1)
	}
}
