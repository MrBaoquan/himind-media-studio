package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	_ "modernc.org/sqlite"
)

type queryRowSource interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readRecord(ctx context.Context, q queryRowSource, kind, id string, revision int, target any) error {
	var data []byte
	var err error
	if revision > 0 {
		err = q.QueryRowContext(ctx, "SELECT payload FROM revisions WHERE kind=? AND id=? AND revision=?", kind, id, revision).Scan(&data)
	} else {
		err = q.QueryRowContext(ctx, "SELECT payload FROM records WHERE kind=? AND id=?", kind, id).Scan(&data)
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

// Reserve SQLite's write lock before reads so separate plugin processes cannot
// both calculate the same revision or mutate an adoption in a deferred snapshot.
func (s *store) writeTransaction(ctx context.Context, fn func(*sql.Conn) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	if err = fn(conn); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

func putRevision(ctx context.Context, conn *sql.Conn, kind, id string, value func(int) any) (int, error) {
	var old int
	err := conn.QueryRowContext(ctx, "SELECT revision FROM records WHERE kind=? AND id=?", kind, id).Scan(&old)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	revision := old + 1
	data, err := json.Marshal(value(revision))
	if err != nil {
		return 0, err
	}
	if _, err = conn.ExecContext(ctx, "INSERT INTO records(kind,id,revision,payload,updated_at) VALUES(?,?,?,?,?) ON CONFLICT(kind,id) DO UPDATE SET revision=excluded.revision,payload=excluded.payload,updated_at=excluded.updated_at", kind, id, revision, string(data), nowUTC()); err != nil {
		return 0, err
	}
	_, err = conn.ExecContext(ctx, "INSERT INTO revisions(kind,id,revision,payload) VALUES(?,?,?,?)", kind, id, revision, string(data))
	return revision, err
}

type store struct {
	db   *sql.DB
	root string
}

func isExtensionAuthoringDir(folder string) bool {
	for parent := filepath.Clean(folder); ; parent = filepath.Dir(parent) {
		for _, marker := range []string{"extensions.json", "plugin.json", "skill.json", "workflow.json", filepath.Join("src", "extension_toolchain.rs")} {
			if info, err := os.Stat(filepath.Join(parent, marker)); err == nil && !info.IsDir() {
				return true
			}
		}
		if filepath.Dir(parent) == parent {
			return false
		}
	}
}

func openStore(workspace string) (*store, error) {
	managedDataRoot := strings.TrimSpace(os.Getenv("HIMIND_PLUGIN_DATA_ROOT"))
	var dataRoot string
	if strings.TrimSpace(workspace) == "" {
		if managedDataRoot == "" {
			return nil, errors.New("workspace_root不能为空")
		}
		dataRoot = filepath.Join(managedDataRoot, "workspaces", "default")
	} else {
		root, err := filepath.Abs(workspace)
		if err != nil {
			return nil, err
		}
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			return nil, fmt.Errorf("工作区不可用：%w", err)
		}
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			return nil, errors.New("工作区必须为已存在的目录")
		}
		key := filepath.Clean(root)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		dataRoot = managedDataRoot
		if dataRoot == "" {
			if isExtensionAuthoringDir(root) {
				return nil, errors.New("不能在扩展开发目录内写入灵感数据，请设置 HIMIND_PLUGIN_DATA_ROOT 或选择扩展开发目录之外的工作区")
			}
			dataRoot = filepath.Join(root, ".himind-media", "inspiration")
		}
		dataRoot = filepath.Join(dataRoot, "workspaces", digest(key)[:24])
	}
	if err := os.MkdirAll(dataRoot, 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dataRoot, "inspiration.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout=10000; PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS records(kind TEXT NOT NULL,id TEXT NOT NULL,revision INTEGER NOT NULL,payload TEXT NOT NULL,updated_at TEXT NOT NULL,PRIMARY KEY(kind,id)); CREATE TABLE IF NOT EXISTS revisions(kind TEXT NOT NULL,id TEXT NOT NULL,revision INTEGER NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(kind,id,revision));`); err != nil {
		db.Close()
		return nil, err
	}
	return &store{db: db, root: dataRoot}, nil
}

func (s *store) close() { s.db.Close() }

func (s *store) get(kind, id string, target any) error {
	var data []byte
	if err := s.db.QueryRow("SELECT payload FROM records WHERE kind=? AND id=?", kind, id).Scan(&data); err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func (s *store) list(kind string, limit int) ([]json.RawMessage, error) {
	if limit < 1 || limit > 2000 {
		limit = 200
	}
	rows, err := s.db.Query("SELECT payload FROM records WHERE kind=? ORDER BY updated_at DESC,id LIMIT ?", kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		items = append(items, json.RawMessage(data))
	}
	return items, rows.Err()
}

func (s *store) listRevisions(kind string) ([]json.RawMessage, error) {
	rows, err := s.db.Query("SELECT payload FROM revisions WHERE kind=? ORDER BY rowid DESC LIMIT 2000", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		items = append(items, json.RawMessage(data))
	}
	return items, rows.Err()
}

// A revision and the current projection commit together; feedback is a separate kind.
func (s *store) put(kind, id string, value any) (int, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return 0, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var revision int
	err = tx.QueryRow("INSERT INTO records(kind,id,revision,payload,updated_at) VALUES(?,?,1,?,?) ON CONFLICT(kind,id) DO UPDATE SET revision=records.revision+1,payload=excluded.payload,updated_at=excluded.updated_at RETURNING revision", kind, id, string(data), nowUTC()).Scan(&revision)
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec("INSERT INTO revisions(kind,id,revision,payload) VALUES(?,?,?,?)", kind, id, revision, string(data)); err != nil {
		return 0, err
	}
	return revision, tx.Commit()
}

func (s *store) artifact(id, kind string, value any) (map[string]any, error) {
	if err := validateID(id); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	folder := filepath.Join(s.root, "snapshots")
	if err = os.MkdirAll(folder, 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(folder, id+".json")
	file, err := os.CreateTemp(folder, ".snapshot-*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil {
		return nil, writeErr
	}
	if syncErr != nil {
		return nil, syncErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	// Publish complete bytes atomically without replacing an existing snapshot.
	if err = os.Link(file.Name(), path); errors.Is(err, os.ErrExist) {
		existing, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		if string(existing) != string(data) {
			return nil, errors.New("快照标识已存在且内容不同")
		}
	} else if err != nil {
		return nil, err
	}
	return artifactEnvelope(path, id, kind, data), nil
}

func artifactEnvelope(path, id, kind string, data []byte) map[string]any {
	return map[string]any{"artifact_id": id, "artifact_type": kind, "uri": "file:///" + strings.ReplaceAll(path, "\\", "/"), "sha256": bytesDigest(data), "size_bytes": len(data)}
}
