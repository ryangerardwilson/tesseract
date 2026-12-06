## ADDED Requirements

### Requirement: Holding f or b stacks ten second seeks and the release plays

While a track is loaded, `f` SHALL seek forward and `b` SHALL seek backward. The press SHALL show one stack of 10 seconds and MUST NOT start playback. Further stacks of 10 seconds SHALL arrive while the key stays down, and the gap between stacks SHALL shrink smoothly as the hold goes on. The shown place SHALL be the position when the hold began plus the stacks, and it MUST NOT be before the start of the track. Releasing the key SHALL play that place once. A terminal press that never repeats SHALL play one stack of 10 seconds once the press has gone quiet. Repeats SHALL keep that hold, and the play SHALL wait until the repeats stop. `f` and `b` MUST do nothing when no track is loaded.

#### Scenario: The press does not play

- **GIVEN** a track is playing one minute in
- **WHEN** `f` goes down
- **THEN** playback MUST stay where it is
- **AND** the shown place MUST be one minute and 10 seconds

#### Scenario: The release plays the stacks

- **GIVEN** `f` is held and two stacks of 10 seconds are showing from the one minute mark
- **WHEN** `f` is released
- **THEN** the track MUST play once from one minute and 20 seconds

#### Scenario: The gaps shrink

- **GIVEN** a hold has just begun
- **WHEN** the hold has lasted one second, and then three seconds
- **THEN** the gap before the next stack MUST be shorter each time

#### Scenario: Backward stops at the start

- **GIVEN** a track is playing 5 seconds in
- **WHEN** `b` is held
- **THEN** the shown place MUST be the start
- **AND** releasing `b` MUST play from the start

#### Scenario: A quiet press plays one stack

- **GIVEN** a track is playing one minute in, in the terminal
- **WHEN** `f` is pressed and does not repeat
- **THEN** the track MUST play once from one minute and 10 seconds

#### Scenario: No track ignores the key

- **GIVEN** no track is loaded
- **WHEN** `f` is pressed
- **THEN** nothing MUST play
