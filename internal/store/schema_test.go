package store

import (
	"encoding/json"
	"os"
	"stepprint/internal/model"
	"testing"
)

func TestEventSchema(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, raw := range []string{`{"Session":"old","Hook":"PostToolUse","Tool":"apply_patch","Path":"x","Before":"red","After":"blue"}`, `{"SchemaVersion":99}`} {
		if _, err := db.db.Exec("INSERT INTO events(session,path,call_id,hook,created,payload) VALUES('old','x','a','PostToolUse',0,?)", []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	old, err := db.Get(1)
	if err != nil || old.SchemaVersion != 0 || old.Before != "red" || old.After != "blue" {
		t.Fatal(old, err)
	}
	if _, err := db.Get(2); err == nil {
		t.Fatal("future schema accepted")
	}
	if err := db.Add(model.Event{Session: "new", Hook: "Stop"}); err != nil {
		t.Fatal(err)
	}
	row, err := db.Get(3)
	if err != nil || row.SchemaVersion != 1 {
		t.Fatal(row, err)
	}
	schema, err := os.ReadFile("../../docs/event-v1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Properties map[string]map[string]any
		Required   []string
	}
	if err := json.Unmarshal(schema, &spec); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := db.db.QueryRow("SELECT payload FROM events WHERE id=3").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if len(obj) != len(spec.Properties) || len(obj) != len(spec.Required) {
		t.Fatal("schema field count mismatch")
	}
	for _, name := range spec.Required {
		value, ok := obj[name]
		rule := spec.Properties[name]
		if !ok || rule == nil {
			t.Fatal(name)
		}
		switch name {
		case "SchemaVersion":
			if value != rule["const"] {
				t.Fatal(name)
			}
		case "ID":
			if rule["type"] != "integer" || value != float64(0) {
				t.Fatal(name)
			}
		default:
			if _, ok := value.(string); !ok || rule["type"] != "string" {
				t.Fatal(name)
			}
		}
	}
}
