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

## What the time goes to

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
