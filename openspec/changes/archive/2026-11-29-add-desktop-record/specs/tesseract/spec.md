## MODIFIED Requirements

### Requirement: Session snapshots persist through nebula

Tesseract SHALL store session snapshots in a sqlite file it owns, `$XDG_RUNTIME_DIR/tesseract/tesseract.sqlite`, and SHALL back that file up through nebula's `s3` command to `s3://backups/tesseract.sqlite` after a snapshot that saves at least one session. It MUST NOT call nebula's `sql` command. A missing local file SHALL be fetched from s3 before it is opened. The shared code lives in `internal/appdb`.

#### Scenario: A snapshot is written

- **GIVEN** `s3` from nebula is on `PATH`
- **WHEN** tesseract saves a session snapshot
- **THEN** it MUST write the sqlite file `tesseract.sqlite` under the runtime directory
- **AND** it MUST put that file to `s3://backups/tesseract.sqlite`
- **AND** it MUST NOT call `sql`
