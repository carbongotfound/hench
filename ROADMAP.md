# Where Hench is going

In order. Nothing here has a date. Whoever builds one: read `AGENTS.md` first, and move the line to Done in the same change.

## Now

- **Try the safety check with a real model.** `HENCH_CHECK=haiku go test -run TestCheckForReal -v .` on a computer where Claude Code is signed in. It has 11 cases with a right answer. Wrong ones: fix the words in `check.go` first, a bigger model second.
- **Apple's own certificate** ($99 a year). Only for the "not opened" warning, the permissions survive updates without it.

## Next

- **Get the old version of a file back.** Hench already keeps one for two weeks (`keep` in `job.go`), but there's no button. "What it did" is the place for it.
- **Take over the mouse** while you watch a bot, and hand it back.
- **Smooth video** for watching, only if two pictures a second feels too slow: ScreenCaptureKit on a Mac, Windows.Graphics.Capture on Windows. A lot more code and memory.

## Later

- **Dictation.** Talk instead of type, with a Whisper model that runs on the main computer. Off until you turn it on and pick a model to download. Large turbo (about 570 MB) is the one to recommend, Small (190 MB) for old computers. Not the dictation of Windows and macOS: tried, bad.
- **Voice.** Bots that answer out loud. After dictation, because it needs that to be good first.
- **From your phone.** The window in a phone's browser, over Tailscale or Meshnet. Mostly a layout and sign-in job.

## Not doing

A computer of the bots' own in the cloud, a Share button, accounts, or anything that sends what you do to us.

## Done

- 0.2.0 (in beta): autonomy levels, the safety check, permissions that survive updates, watching a bot use the screen, files that open inside Hench.
- 0.1.0: the launch.
