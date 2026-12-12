# Reliability study

Version 1.6.1, 2026-12-12.

## Method

- Read every feature's path from the button to the database and listed what could go wrong.
- Wrote a test for most faults and watched it fail before fixing it. Faults without one are marked *no test*.
- Ran the full browser set 5 times in Chromium and Firefox: 400 of 400 passed.
- Treated every test that failed only sometimes as a fault until explained. That found 4 of the faults below.

## Faults fixed

### Now and Focus

- The timer jumped back when Focus was opened or closed. Each page measured the clock against old cached data.
- Esc left full screen but not Focus.
- Editing a second task showed the first one's details and could save them over it.
- Adding time to a task wiped a title being typed.
- Typing notes and then pressing Pause lost one of the two.
- Notes were lost when the page was left or closed.
- Tasks added quickly, or moved several places quickly, were dropped.
- Focus showed no errors and no offline message.
- The screen could turn off in Focus after switching tabs (*no test*).
- Starting several tasks at once failed with a conflict.
- A deleted task still blocked its time, so new sessions were refused.

### Saving

- A save that failed lost what was typed. It now stays on screen with "Try again", and timers count from the first press.
- An entry added while the list was loading was saved but did not show.
- Ctrl+Z right after a delete did nothing.
- Two changes to the same item at the same moment lost one of them.
- A form left open overnight logged to the day before.
- The weekly reflection carried over to other weeks. It is now kept per week until completed.

### Live updates and connection

- One failing request made the page reload everything in a loop, about 220 requests a second.
- Changes made while live updates were down never showed.
- Live updates stayed dead after the computer slept.
- A slow old answer could replace a newer one.
- A server that could not be reached looked like being signed out.

### Account and data

- Signing out everywhere left other tabs open and updating.
- Signing out without a connection showed the sign-in page while still signed in.
- An export made while a timer ran imported that time as 0.
- Deleted tasks were never removed for good.

## Coverage

| Feature | Checked by |
| --- | --- |
| Now, Focus, clock in/out | browser and API tests |
| Log, people, commitments, goals, wins | browser and API tests |
| Weekly review, search, palette, shortcuts | browser and API tests |
| Live updates, offline, sleep, new day | browser tests |
| Reminder emails | browser test with a local mail server |
| Export and import | API tests |
| Google sign-in | API tests with a stand-in for Google |
| Database connections cut | by hand: one request fails, the next works |

## Known limits

- Importing the same file twice adds everything twice.
- Undo for "Marked done" appears only once the server has answered.
- Times in the edit window use the device's time zone, not the one in Settings.
- The development containers do not start again after a reboot.
- Not tested: Safari, the production server, real Google sign-in, Go's race detector.

## Running the tests

See [Testing](../README.md#testing). The tests for this study are `frontend/e2e/reliability.spec.ts` and `backend/internal/app/reliability_test.go`.
