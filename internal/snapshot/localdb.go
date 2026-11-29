package snapshot

import "github.com/ryangerardwilson/tesseract/internal/appdb"

// The application owns this sqlite file, kept by internal/appdb. Nebula sql
// is the Postgres interface and is not called. Nebula s3 backs the file up.

type appModel = appdb.Model

func dbFile(name string) string {
	return appdb.File(name)
}

func prepareAppDB(path, name, models string) error {
	return appdb.Prepare(path, name, models)
}

// publishObject keeps the session snapshot's behavior: a failed put is not
// reported.
func publishObject(path, name string) {
	_ = appdb.PublishObject(path, name)
}

func adoptSQLite(dir, legacy, destPath string) error {
	return appdb.AdoptSQLite(dir, legacy, destPath)
}

func sqliteQueryJSON(path, sql string, dest any) error {
	return appdb.QueryJSON(path, sql, dest)
}

func sqliteExec(path, sql string) error {
	return appdb.Exec(path, sql)
}

func applyModels(path, text string) error {
	return appdb.ApplyModels(path, text)
}

func parseModels(text string) []appModel {
	return appdb.ParseModels(text)
}

func createSQL(model appModel) string {
	return appdb.CreateSQL(model)
}

func userVersion(path string) (int, error) {
	return appdb.UserVersion(path)
}
