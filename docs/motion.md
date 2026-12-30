# Motion: saying what happened

When something is done to a thing in a list, the thing itself says so, where the
eyes already are. These are the rules of Selkeä, the design system of the owner's
apps (its section Feedback, 2026-12-27), as this app follows them: change both
together. The times, easings and
motions are in [`frontend/src/motion.css`](../frontend/src/motion.css), which
knows nothing about mail.

## Three questions

**1. How much changed?** The feedback is as big as the change.

| What happened | Who says it | In mail |
|---|---|---|
| The thing leaves | the whole row: a strip | archive, delete, move, spam, snooze |
| It stays, and was given a mark | the mark itself: it leaps up large, hangs, falls to its own size and lands with a squash. It then stays | Later, star |
| It stays, and lost its mark | the mark swells a little and is gone | off Later, star removed |
| It stays, and a small thing changed, as happens all the time | the mark pops in or shrinks away, small | the unread dot |
| It stays, and nothing about it changed | nothing on it; a notification | copy |

**2. Which family does it belong to?** For things that leave. Hue, icon and motion
say it together. No
two families share a hue, and none follows the accent, which the user picks.

| Family | Hue | Motion | In mail |
|---|---|---|---|
| Done with | green | behind | archive |
| Sorted | teal | behind | move |
| Thrown away | red | behind, with a slanted edge | delete, delete for good |
| Refused | amber | a curtain closes | spam |
| Time | violet | ahead | snooze |
| Unmarked | grey | behind | the same acts in a list of marked mail, which the mail then leaves |

A mark has the colour of its own icon: the star is yellow, the bookmark follows
the accent.

**3. Can it be undone?** That alone decides how severe it looks: the strength of
the colour and the time it stands.

| Level | When | Strip | To read |
|---|---|---|---|
| Act | the thing leaves and can be brought back | 38 % of the hue | 0.54 s |
| Final | it cannot be undone | all hue, darkened, white words | 0.90 s |

Most acts can be undone, so nothing about them should frighten. Final is kept
for what really is final, and so it is noticed. It comes after a confirmation,
never instead of one.

The words say it all once more, on the strip or in the notification, so nothing
depends on seeing colour or motion.

## Before the act: the offer

A mark that can be given is a button on the thing itself. Not yet in Selkeä.

1. The active row shows the outline of each mark, grey.
2. The icon pointed at grows by a third and fills lightly with its own colour.
3. Pressed, it gives in a little, and the mark leaps up.

The buttons for acts that make the thing leave grow the same way and take the
hue of their family. A mark that is set shows without pointing. Nothing on the
row moves for any of this, nor when selecting starts: the checkbox takes the
place of the buttons.

## Four motions

Sideways is time, as text is read: ahead is to the right, behind is to the left.

| Motion | Meaning |
|---|---|
| `leave-behind`: draws in to the left | past: done with, gone from here |
| `leave-thrown`: the same with a slanted edge | past, and thrown away |
| `leave-ahead`: wiped to the right | future: comes back |
| `leave-shut`: a curtain closes | refused, neither past nor future |

A new action takes the motion of its meaning. A new motion needs a new meaning.
Where text is read from right to left, the axis would turn with it; no app of
ours does that yet.

## Rules

1. **At once.** The strip or the mark is there the moment the user acts, before
   any answer. If the answer is no, it is taken back.
2. **Words stand still** while they are read, and never move. Only the strip's
   edge does.
3. **Sideways.** A row is some eight times as wide as it is high. An edge going
   up or down crosses all the words at once; sideways the eye can follow it.
4. **A shape keeps its shape.** A slanted edge that comes and goes looks like a
   fault. One that keeps its angle to the end is a thing that moves.
5. **Weight.** Wipes go slow-fast-slow. Icons settle with a little overshoot.
   The gap starts to close just before the wipe ends.
6. **Icons hint.** The box shuts its lid, the bin crumples a little, the spam
   sign is cut to strips. A few pixels, over before the wipe.
7. **The eyes stay, the hands do not wait.** While the strip is read, the
   highlight and the open item stay where they are. They go on together when the
   strip starts to leave, so there is one place to look at a time. A key, a
   click or a menu command ends that at once and takes the next item. Undo and a
   refusal leave everything where it was. Not yet in Selkeä, which still says
   that the next item is active when the action starts.
8. **Large for a moment, then its own size.** A small mark far from the eye is
   missed. It draws the eye by leaping to nearly three times its size, inside
   its own row, and falls back. Draw it at its largest and shrink it to rest:
   a web view stretches the picture it already has, and a small one blurs.
9. **Less motion.** With `prefers-reduced-motion` the strip shows for the same
   time and is then gone. Settings has the same choice: full, less (the words
   stand as long, the wipe is quicker, icons are still) or none
   (`lib/motionSetting.svelte.ts`). The computer's wish always wins.
10. **Together is one.** Neighbours acted on together are one block, without a
    line or a gap where they meet, as they are when selected. Each still says its
    own words. Not yet in Selkeä.

## Times

| Token | Time | |
|---|---|---|
| `--motion-read` | 540 ms | the words stand still |
| `--motion-read-final` | 900 ms | the same, for what cannot be undone |
| `--motion-leave` | 280 ms | the wipe |
| `--motion-close` | 200 ms | the gap, from 80 ms before the wipe ends |
| `--motion-settle` | 280 ms | the icon, within the reading time |

In all 0.94 s for a thing that leaves, 1.30 s if for good. A mark
leaps for 0.62 s and goes in 0.26 s; the unread dot takes 0.32 s and 0.20 s
(`src/lib/markMotion.ts`). The app
takes the row away at `MESSAGE_EXIT_ANIM_DURATION_MS` or
`FINAL_EXIT_ANIM_DURATION_MS`; a test keeps them equal to the tokens.

## Tried and left out

- Rows that slide, fall or shake: the words move while they are read.
- Wipes up and down: too short a way to follow.
- A strip over a thing that stays: it looks as if it left. A tag over a third of
  it: neither reads well nor looks good.
- An opening curtain for what comes back, and a funnel for what is thrown away:
  the time axis says both with less to learn.
