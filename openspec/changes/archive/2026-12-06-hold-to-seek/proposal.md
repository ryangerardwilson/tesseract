## Why

Holding `f` or `b` restarts the track on every key repeat, one 10 second jump at a time. The restarts pile up and the place does not move smoothly.

## What Changes

- While `f` or `b` is held, musica stacks steps of 10 seconds and does not start playback.
- The gap between stacks starts long and shrinks smoothly for as long as the key is held.
- The shown place is where the track was when the hold began, plus those stacks, and it does not go before the start.
- Releasing the key plays that place once. In the terminal, where a release is not reported, a press that stays quiet plays one stack, and repeats play when they stop.

## Non-goals

- No change to the size of a stack. It stays 10 seconds.
- No seek while a text prompt or the help view is open.
- No reading of the track's duration. A forward hold may pass the end.

## Capabilities

### Modified Capabilities

- `musica`: holding `f` or `b` stacks 10 second seeks, and the release plays.

## Impact

`internal/musica/app`. The Super+T center sends `f` and `b` on press and release. That launcher lives in the home repository.
