## ADDED Requirements

### Requirement: tesseract reboot saves before it reboots
`tesseract reboot` SHALL save, in this order: the session snapshot `tesseract snapshot sessions` writes, followed by an s3 upload of each of tesseract's own runtime databases whose put error is checked; `nebula keep sweep`; and `nebula keep flush` with a wait longer than keep's 20 second default, followed by `nebula keep status`. It SHALL NOT add keep targets or name a host, bucket, or keep path list. When any step fails, or any name keep tracks is not caught up when the wait ends, it SHALL print what failed, naming each lagging database, and SHALL NOT reboot. After a clean save it SHALL print one line naming the session snapshot and each saved database, then run `sync` and `systemctl reboot`. It SHALL NOT force a reboot; a refused `systemctl reboot` SHALL be reported with a non-zero exit. It SHALL NOT print file contents, tokens, or rows.

#### Scenario: A failed snapshot stops the reboot
- **GIVEN** the session snapshot or its upload fails
- **WHEN** the operator runs `tesseract reboot`
- **THEN** the failure SHALL be printed, nebula SHALL NOT be called, and the machine SHALL NOT reboot

#### Scenario: A lagging database stops the reboot
- **GIVEN** `nebula keep status` still shows `nlp` as not `ok` after the flush wait
- **WHEN** the operator runs `tesseract reboot`
- **THEN** `nlp` SHALL be printed and the machine SHALL NOT reboot

#### Scenario: A clean save reboots
- **GIVEN** the snapshot is uploaded and every keep name is `ok` after the flush
- **WHEN** the operator runs `tesseract reboot`
- **THEN** it SHALL print what was saved, run `sync`, and then run `systemctl reboot`

#### Scenario: A refused reboot is reported
- **GIVEN** a clean save and polkit refuses `systemctl reboot`
- **WHEN** the operator runs `tesseract reboot`
- **THEN** it SHALL say the reboot was refused and exit non-zero
