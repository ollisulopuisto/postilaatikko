# Credits

Postilaatikko is a fork of [Eterno Mail](https://github.com/wesleiaqui/EternoMail), which is based on [Aerion](https://github.com/hkdb/aerion). This page lists what was taken from other projects after the fork, and from where. Add a row in the same change that uses someone's code or idea.

**Code** means their code is in ours, under its licence. **Idea** means we wrote our own version after seeing theirs.

| What | From | Kind | Licence |
|---|---|---|---|
| Building read receipts from a sender's address and subject (`internal/smtp/mdn.go` and its tests) | [Aerion v0.3.7](https://github.com/hkdb/aerion/releases/tag/v0.3.7), reported there by PineappleEmperor | Code | Apache-2.0 |
| A draft is never stored readable when encryption fails | Aerion v0.3.7, reported by PineappleEmperor | Idea | Apache-2.0 |
| Read receipts use the sending server's own login | Aerion v0.3.7, reported by PineappleEmperor | Idea | Apache-2.0 |
| A sign-in ignores requests that are not its own answer | Aerion v0.3.7, reported by PineappleEmperor | Idea | Apache-2.0 |
| Leaving a mailing list from its mail: one click, then mail, then a web page (`internal/unsubscribe`) | [Petrel](https://github.com/Unfield/petrel) | Idea | MIT |
| A reminder that brings a sent mail back when nobody replies (`internal/replyreminder`) | [Velo](https://github.com/avihaymenahem/velo) and [monday](https://github.com/dopeCape/monday) | Idea | Apache-2.0, MIT |

Aerion is copyright its authors and licensed under the [Apache License 2.0](../LICENSE).
