# Motion: saying what happened

When something is done to a thing in a list, the thing itself says so, where the
eyes already are. This is written to be used in any app, not only for mail; the
owner means it for Selkeä once it has proved itself here. The times, easings and
motions are in [`frontend/src/motion.css`](../frontend/src/motion.css), which
knows nothing about mail.

## Three channels, one job each

| Channel | Says | Example |
|---|---|---|
| Colour | what kind of thing it was | green done, red destroyed, amber warning or star, blue sorted, violet time, grey undone |
| Icon | what was done | a box, a bin, a clock |
| Motion | where the thing went | see below |

The words say it all once more, so nothing depends on seeing colour or motion.

## Five motions

| Motion | Meaning | In mail |
|---|---|---|
| `leave-away`: wiped to the right | put away, or marked | archive, Later, star |
| `leave-elsewhere`: wiped to the left | goes elsewhere, or a mark is taken off | move, off Later, star removed |
| `leave-shut`: a curtain closes | shut out | spam |
| `leave-drain`: the curtain closes with slanted edges, a funnel | thrown away | delete |
| `leave-open`: a curtain opens | comes back by itself | snooze |

A new action takes the motion of its meaning. A new motion needs a new meaning.

## Rules

1. **At once.** The strip is there the moment the user acts, before any answer.
2. **Words stand still.** 0.54 s to read, and they never move. Only the strip's
   edge does.
3. **Sideways.** A row is some eight times as wide as it is high. An edge going
   up or down crosses all the words at once; sideways the eye can follow it.
4. **A shape keeps its shape.** A slanted edge that comes and goes looks like a
   fault. One that keeps its angle to the end is a thing that moves.
5. **Weight.** Wipes go slow-fast-slow. Icons settle with a little overshoot.
   The gap starts to close just before the wipe ends.
6. **Icons hint.** The box shuts its lid, the bin crumples a little, the spam
   sign is cut to strips. A few pixels, over before the wipe.
7. **Nobody waits.** The next item is active when the action starts. A quick
   second key press takes the next item while the first still says its piece.
8. **Less motion.** With `prefers-reduced-motion` the strip shows for the same
   time and is then gone.

## Times

| Token | Time | |
|---|---|---|
| `--motion-read` | 540 ms | the words stand still |
| `--motion-leave` | 280 ms | the wipe |
| `--motion-close` | 200 ms | the gap, from 80 ms before the wipe ends |
| `--motion-settle` | 280 ms | the icon, within the reading time |

In all 0.94 s for a thing that leaves and 0.82 s for one that stays. The app
takes the row away at `MESSAGE_EXIT_ANIM_DURATION_MS` and the strip at
`ROW_MARK_MS`; a test keeps them equal to the tokens.

## Tried and left out

- Rows that slide, fall or shake: the words move while they are read.
- Wipes up and down: too short a way to follow.
