# Opening and archiving a mail, 2026-12-24

How long the owner waits, measured with the start and end points Hyperbox
publishes (`docs/bench/README.md` in daedlock/hyperbox): from the action to the
first screen frame that shows its result.

`frontend/bench/speed.mjs`, production build at f78ef3a0, Playwright WebKit 27.2,
Apple M1 Max, 60 Hz, window 1600 × 1000, made-up mail (a third plain text, a third
simple HTML, a third newsletters of about 40 kB), 18 opens and 15 archives per row.
Milliseconds.

| | Median | p95 |
| --- | ---: | ---: |
| Open, helper answers in 3 ms | 66 | 87 |
| Open, helper 70 ms away | 178 | 189 |
| Open, 70 ms away, pointed at for 0.25 s first | 180 | 197 |
| Archive, first visible change | 56 | 75 |
| Archive, row gone, 50 rows loaded | 272 | 282 |
| Archive, row gone, 100 rows loaded | 388 | 409 |
| Hyperbox: open (80 threads, RTX 5080, Linux, their own figures) | 17 | 34 |
| Hyperbox: archive, row gone (same) | 35 | 51 |

Scrolling 85 loaded rows for 5 s: 4 of 298 frames late (over 25 ms).

## Correction and first fix, later the same day

The rows above with a helper 70 ms away are too good. The tool let the app ask
twice (thread, split). Counted with a test helper, the app asked at least nine
times in a row: capabilities twice, accounts, folders (once per account until the
folder was found), thread, capabilities, header, text, split. Now the thread
brings its stored texts and their splits, and the app remembers whose folder it
is: one trip (`TestRemoteOpenIsOneTrip`). Same machine, 18 opens per row, run one
after the other (`--trips 5,3,1` for the old version):

| | Old median | Old p95 | New median | New p95 |
| --- | ---: | ---: | ---: | ---: |
| Open, helper answers in 3 ms | 120 | 147 | 64 | 101 |
| Open, helper 70 ms away | 675 | 694 | 126 | 133 |
| Same, pointed at for 0.25 s first | 463 | 543 | 70 | 104 |

A mail whose text the helper has not downloaded yet, an encrypted one, and texts
past 512 KiB in one thread still take three trips more (header, text, split).
An app or helper of the older version works with the newer one, at the old speed.

## What the time went to before the fix

- **Two questions in a row.** The reader reads the thread (`GetConversation`) and
  only then asks how to split the text (`GetReplyContent`). Each is a trip to the
  helper. Pointing at a row fetches only the first, so it saves nothing.
- **Drawn twice.** When the copy on screen has been checked against the helper,
  `ConversationMessage` drops its plan and the mail is torn down and drawn again,
  also when nothing changed.
- **A fade of 220 ms** when archiving (`MESSAGE_EXIT_ANIM_DURATION_MS`), on purpose.
  With more rows loaded the row takes longer to go; the cause is not traced.

The owner's helper itself is quick: over two days a thread took 3 ms (p95 22) and
a body 3 ms (p90 159, p95 810). Contact search took 3.6 s (median of 16).

## Not covered

The Wails bridge, the real network, the Mac app's own window and a real mailbox.
The mail's own frame may appear a frame or two later than the open figures say
(median 85 instead of 66 with the near helper). Hyperbox was not run here: its
numbers are from another machine, another system and a local mail store.

## Why archiving slowed down with more rows

Traced the same day with 50, 100 and 200 rows loaded. Two things grew with the page:

- The menu bar works out which commands are available after every change on the
  page. Each command asked by itself whether a composer is open, by searching the
  whole page: 82 searches per update. Now one answer serves them all.
- The open row's marker wrote its colour on the list, which restyled every row in
  it, about 40 ms each time with 200 rows. Now it is written on that row, once.

Archive until the row is gone, WebKit, 15 per row, median / p95 ms:

| Rows loaded | Before | After | Also skipping rows off screen (not in the app) |
| --- | ---: | ---: | ---: |
| 50 | 300 / 322 | 271 / 289 | 256 / 282 |
| 100 | 309 / 370 | 286 / 394 | 267 / 321 |
| 200 | 426 / 464 | 318 / 447 | 273 / 294 |

220 ms of each figure is the fade. The 100-row "before" is lower here than in the
first table (388): that run had just opened many mails, and this one had not.
