// Package peer keeps tesseract's managed sessions: the record of which tmux
// sessions are managed, the row layout rule that makes "abc 3" an address,
// and the peer id stamped on each pane. c3po owns peers, links, messages,
// and root runs; tesseract owns layout and asks c3po through its CLI.
package peer

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
)

// databaseName is the fourth tesseract sqlite file, beside tesseract,
// tesseract-desktop, and tesseract-tools.
const databaseName = "tesseract-peers"

// A managed session keeps its id while its name stays. kind is work or
// root; root is the one permanent root session.
const managedSessionModel = "model managed_session\n" +
	"  id text primary key\n" +
	"  name text not null\n" +
	"  kind text not null\n" +
	"  created_at integer not null\n" +
	"  check (kind in ('work', 'root'))\n" +
	"  check (id <> '' and name <> '')\n" +
	"  index managed_session_name unique name\n"

// Managed is one managed session record.
type Managed struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	CreatedAt int64  `json:"created_at"`
}

func openDB() (string, error) {
	path := appdb.File(databaseName)
	if err := appdb.Prepare(path, databaseName, managedSessionModel); err != nil {
		return "", err
	}
	return path, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// record inserts or keeps the managed session name. A name already
// recorded keeps its id; its kind is updated. An unchanged record is not
// written or published again.
func record(name, kind string) (Managed, error) {
	if m, ok, err := lookup(name); err != nil || ok && m.Kind == kind {
		return m, err
	}
	path, err := openDB()
	if err != nil {
		return Managed{}, err
	}
	sql := fmt.Sprintf("INSERT INTO managed_session(id, name, kind, created_at) VALUES (%s, %s, %s, %d) "+
		"ON CONFLICT(name) DO UPDATE SET kind = excluded.kind",
		appdb.Quote(newID()), appdb.Quote(name), appdb.Quote(kind), time.Now().Unix())
	if err := appdb.Exec(path, sql); err != nil {
		return Managed{}, err
	}
	_ = appdb.PublishObject(path, databaseName)
	m, ok, err := lookup(name)
	if err == nil && !ok {
		err = fmt.Errorf("managed session %s was not recorded", name)
	}
	return m, err
}

// lookup is the record for name.
func lookup(name string) (Managed, bool, error) {
	all, err := list()
	if err != nil {
		return Managed{}, false, err
	}
	for _, m := range all {
		if m.Name == name {
			return m, true, nil
		}
	}
	return Managed{}, false, nil
}

// list is every managed session record, by name.
func list() ([]Managed, error) {
	path, err := openDB()
	if err != nil {
		return nil, err
	}
	var rows []Managed
	err = appdb.QueryJSON(path, "SELECT id, name, kind, created_at FROM managed_session ORDER BY name", &rows)
	return rows, err
}

// forget removes the work record for name, so a new session can take the
// name. The root record is never removed.
func forget(name string) error {
	path, err := openDB()
	if err != nil {
		return err
	}
	if err := appdb.Exec(path, "DELETE FROM managed_session WHERE kind = 'work' AND name = "+appdb.Quote(name)); err != nil {
		return err
	}
	_ = appdb.PublishObject(path, databaseName)
	return nil
}

// rename moves a record to a new name, keeping its id.
func rename(from, to string) error {
	path, err := openDB()
	if err != nil {
		return err
	}
	if err := appdb.Exec(path, "UPDATE managed_session SET name = "+appdb.Quote(to)+" WHERE name = "+appdb.Quote(from)); err != nil {
		return err
	}
	_ = appdb.PublishObject(path, databaseName)
	return nil
}
