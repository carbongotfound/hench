# Where Hench is going

In order. Nothing here has a date. Whoever builds one: read `AGENTS.md` first, and move the line to Done in the same change.

## Now

- **Apple's own certificate** ($99 a year). Only for the "not opened" warning, the permissions survive updates without it.

## Next

- **Dictation**, for 0.3.0. Talk instead of type, with the maker's own local Whisper app built in: hold two keys to talk, or tap for hands-free, and the text lands at the cursor. After that a second hotkey that also sends when you say "send" and mean it, and a wake phrase, off until you turn it on. On a phone it's a mic button in Hench. You pick and download the model. Not the dictation of Windows and macOS: tried, bad.
- **Get the old version of a file back.** Hench already keeps one for two weeks (`keep` in `job.go`), but there's no button. "What it did" is the place for it.
- **Take over the mouse** while you watch a bot, and hand it back.
- **Smooth video** for watching, only if two pictures a second feels too slow: ScreenCaptureKit on a Mac, Windows.Graphics.Capture on Windows. A lot more code and memory.

## Not doing

A computer of the bots' own in the cloud, a Share button, bots that talk out loud, accounts, or anything that sends what you do to us.

## Done

- 0.3.0 (in beta): Hench on your phone's home screen, with notifications, over Tailscale.
- The safety check tried with the real Haiku: all 11 cases right.
- 0.2.0: autonomy levels, the safety check, permissions that survive updates, watching a bot use the screen, files that open inside Hench.
- 0.1.0: the launch.
