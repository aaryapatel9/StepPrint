// Package store persists local StepPrint sessions in hook arrival order.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"stepprint/internal/model"
)

type Store struct {
	db *sql.DB
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(filepath.Join(dir, "stepprint.db"))
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(3000)&_pragma=secure_delete(ON)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err == nil {
		switch version {
		case 0:
			_, err = db.Exec(`
				BEGIN IMMEDIATE;
				CREATE TABLE IF NOT EXISTS events (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					session TEXT NOT NULL,
					path TEXT NOT NULL,
					call_id TEXT NOT NULL,
					hook TEXT NOT NULL,
					created INTEGER NOT NULL,
					payload BLOB NOT NULL
				);
				CREATE INDEX IF NOT EXISTS by_session ON events(session, id);
				CREATE INDEX IF NOT EXISTS by_path ON events(path, id);
				CREATE INDEX IF NOT EXISTS by_call ON events(session, call_id, hook, id);
				PRAGMA user_version = 1;
				COMMIT;`)
		case 1:
		default:
			err = fmt.Errorf("unsupported StepPrint database version %d", version)
		}
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

type scanner interface {
	Scan(...any) error
}

func scan(row scanner) (model.Event, error) {
	var id int64
	var data []byte
	var e model.Event
	if err := row.Scan(&id, &data); err != nil {
		return e, err
	}
	err := json.Unmarshal(data, &e)
	if e.SchemaVersion < 0 || e.SchemaVersion > model.SchemaVersion {
		return model.Event{}, errors.New("unsupported event schema version")
	}
	e.ID = id
	return e, err
}

func (s *Store) Add(e model.Event) error {
	return s.AddBatch([]model.Event{e})
}

// AddBatch commits one hook delivery, including all paths in a patch.
func (s *Store) AddBatch(events []model.Event) error {
	if len(events) == 0 {
		return errors.New("empty hook delivery")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range events {
		if err := insertEvent(tx, e); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertEvent(tx *sql.Tx, e model.Event) error {
	if e.Session == "" || e.Hook == "" {
		return errors.New("event requires session and hook")
	}
	if e.Time == "" {
		e.Time = time.Now().UTC().Format(time.RFC3339Nano)
	}
	created, err := time.Parse(time.RFC3339Nano, e.Time)
	if err != nil {
		return err
	}
	if e.Hook == "PostToolUse" || e.Hook == "PostToolUseFailure" {
		pre, err := scan(tx.QueryRow(`SELECT id, payload FROM events
			WHERE session=? AND call_id=? AND hook='PreToolUse' AND path=? ORDER BY id DESC LIMIT 1`,
			e.Session, e.CallID, e.Path))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if e.CallID != "" && err == nil && pre.Tool == e.Tool && (e.Path == "" || e.Path == pre.Path) {
			e.Path = pre.Path
			e.Before = pre.Before
			e.BeforeHash = pre.BeforeHash
			if pre.Gap != "" {
				e.Gap = strings.TrimSpace(e.Gap + " PreToolUse: " + pre.Gap)
			}
		} else {
			e.Gap = strings.TrimSpace(e.Gap + " No matching PreToolUse.")
		}
	}
	e.SchemaVersion = model.SchemaVersion
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO events(session,path,call_id,hook,created,payload)
		VALUES(?,?,?,?,?,?)`, e.Session, e.Path, e.CallID, e.Hook, created.Unix(), data)
	if err != nil {
		return err
	}
	return nil
}

func (s *Store) Get(id int64) (model.Event, error) {
	return scan(s.db.QueryRow("SELECT id, payload FROM events WHERE id=?", id))
}

func (s *Store) Events(session, path string) ([]model.Event, error) {
	query := "SELECT id, payload FROM events WHERE 1=1"
	var args []any
	if session != "" {
		query += " AND session=?"
		args = append(args, session)
	}
	if path != "" {
		query += " AND path=?"
		args = append(args, path)
	}
	rows, err := s.db.Query(query+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []model.Event
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (s *Store) Purge(session string) error {
	if session == "" {
		return errors.New("purge requires a session")
	}
	_, err := s.db.Exec("DELETE FROM events WHERE session=?", session)
	return err
}

// Retain applies the same policy used by manual cleanup at session end.
func (s *Store) Retain(days, maxMB int) error {
	_, err := s.Cleanup(days, maxMB, false)
	return err
}

type Removal struct {
	Session, Reason string
	Bytes           int64
}

// Cleanup plans and optionally deletes under the same immediate transaction.
// Rank by arrival order, but expire only when all activity predates the cutoff.
func (s *Store) Cleanup(days, maxMB int, preview bool) ([]Removal, error) {
	if days < 0 || days > 3650000 || maxMB < 0 || int64(maxMB) > ((1<<63)-1)>>20 {
		return nil, errors.New("retention limits out of range")
	}
	if days == 0 && maxMB == 0 {
		return nil, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Unix()
	rows, err := tx.Query("SELECT session,MAX(created),SUM(length(payload)) FROM events GROUP BY session ORDER BY MAX(id) DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var plan []Removal
	var total int64
	for rows.Next() {
		var item Removal
		var last int64
		if err := rows.Scan(&item.Session, &last, &item.Bytes); err != nil {
			return nil, err
		}
		if days > 0 && last < cutoff {
			item.Reason = "age"
		} else {
			total += item.Bytes
			if maxMB == 0 || total <= int64(maxMB)<<20 {
				continue
			}
			item.Reason = "size"
		}
		plan = append(plan, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if preview {
		return plan, nil
	}
	for _, item := range plan {
		if _, err := tx.Exec("DELETE FROM events WHERE session=?", item.Session); err != nil {
			return nil, err
		}
	}
	return plan, tx.Commit()
}

// Check exercises the event table without retaining a diagnostic event.
func (s *Store) Check() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec("INSERT INTO events(session,path,call_id,hook,created,payload) VALUES('','','','doctor',0,?)", []byte("{}"))
	return err
}
