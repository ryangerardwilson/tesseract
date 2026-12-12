# slack-desk Specification

## Purpose
Define how `tesseract slack refresh` classifies the Slack desk: which Grok program it runs and what that run may not do.
## Requirements
### Requirement: The desk refresh runs the real Grok
`tesseract slack refresh` SHALL classify with the real Grok program, never a c3po shim. When the configured Grok (`SLK_GROK`, `SLK_GLM`, the config's `grok`, or `grok`) is a bare name, tesseract SHALL run the first executable of that name on PATH that is not a c3po shim (a file whose first bytes hold `# c3po shim`), not under `omarchy/agent-accounts/bin`, and not an Omarchy account wrapper (a file whose first bytes hold `omarchy-agent-account-exec`). A configured path that is a real program SHALL be used as given; one that is a shim, wrapper, or dispatcher SHALL be skipped and its name looked up on PATH as above. When no real program is left, the refresh SHALL fail naming Grok and run nothing. The classifier's JSON SHALL stay on stdout, and the refresh SHALL NOT make a tmux session.

#### Scenario: A shim leads PATH
- **GIVEN** a `grok` marked `# c3po shim` precedes a real `grok` on PATH, and the configured Grok is `grok`
- **WHEN** the refresh classifies a workspace
- **THEN** the real `grok` SHALL run and its JSON on stdout SHALL be the classification
- **AND** the shim SHALL NOT run and no tmux session SHALL be made

#### Scenario: A configured path is a shim
- **GIVEN** `SLK_GROK` is an absolute path to a `# c3po shim` and a real `grok` is on PATH
- **WHEN** the refresh classifies a workspace
- **THEN** the real `grok` on PATH SHALL run

