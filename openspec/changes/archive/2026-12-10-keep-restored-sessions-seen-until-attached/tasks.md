## Tasks

- [x] Clear `restored_at` only on an attached poll and report `agent_unseen` 0 while it is set (`internal/snapshot/agent.go`)
- [x] Replace the 2.1.1 case that ended the restore on the first idle poll: restore, idle, working, idle stays seen with the marker set; attach clears it and stays seen; later detached work is unseen; a skipped session keeps its state (`TestNextAgentStateMarksUnseenWork`, `TestRestoreStaysSeenUntilAttached`, `TestRestoreMarksRestoredSessionsSeen`; `GOWORK=off go test ./internal/snapshot/`)
- [x] Bump tesseract to 2.1.2
- [x] Validate with `openspec validate keep-restored-sessions-seen-until-attached --strict`
