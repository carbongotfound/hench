# Working on Hench

For any AI agent that picks this up. Read this first, then `README.md` for what the app does and which file does what. The code is small on purpose, so read it too.

## Who it's for

Anyone with a Mac or a Windows PC, one computer or several. The setup to keep in mind: a Windows PC at 1920x1080 with a Mac mini as the brain, linked over Meshnet or Tailscale. Every install watches this repo's releases, so **a push with a new version is offered to everyone within the hour**. Don't push something you haven't tried.

When you report back: short and blunt, say plainly what wasn't tested, and show pictures of UI changes. Never use em dashes or en dashes, in chat or in the app.

## Decided (don't undo these)

- **It has its own look and must not look like Grok Bot.** No Grok names, logos or characters. No left rail of avatars, no floating name pill, no side panel with a giant mascot, no banner page, no grey rounded cards.
- **Never show tokens** or token counts anywhere. Saving them still matters a lot, just silently. Settings, Usage limits shows how full the Claude plan is in percent, and from 80% on a line above the message box warns, which Claude Code sends along with its answers (`plan.go`).
- Quiet, neutral UI. Colour belongs to the hill, the mascots and the user's own messages, never to buttons, cards or prompts.
- Mascots are friendly pixel blobs. No animals, no robots, nothing glossy or "AI looking". Names: Guv, Snoop, Kludge, Blurb, Smudge, Budge, Noggin, Whim.
- Sounds are soft and only for the first run, a finished job and a bot that needs you (`ui/sound.js`). Real recordings, never synth beeps. Settings, General has the volume.
- Versions started over at 0.1.0 for the launch, so 0.1.0 is newer than any 2.x still running somewhere (`alreadyRunning` in `update.go`).
- Updates are never installed by themselves. The window asks, waits for the bots to finish, then restarts. From a linked computer it updates both, the main one first (`updateNow` in `ui/app.js`, `afterBots` in `update.go`).
- What's new pops up only for changes people notice, every three days at most (`ui/news.js`). Most versions get no entry.
- It has to work with one computer and nothing else. Linking is extra.
- No voice for now. A button for the dictation of Windows and macOS was tried and dropped because it's bad; if it comes back, then with a Whisper model the user picks and downloads. No computer of the bots' own, no Share button. Little RAM and disk (about 20 MB RAM for the Go side).
- Bots just get on with it. They ask only before sending, buying, deleting for good, and a few risky tricks, and not even then if the user already said so. Buying always needs a clear yes.
- Bots can use the apps on a screen (from the user's own Reach and reach-mac). Asked once for all computers, then Settings, Permissions. Never Hench's own window, never typing in a terminal, never a password box, and a button called Send, Buy or Delete asks like anything else.
- Bots may change their own instructions when told to, without a card.
- A bot stays with a slow job and says when it's finished, without being asked (`wait` in `tools.go`). A message sent meanwhile gets its answer right away.
- Every bot learns by itself and knows its own things. Quietly: nothing under a message says so, it shows under Knows.
- The status line says what the bot is doing in its own words ("Checking pc specs"), never the command.
- Pinning makes a big square. No bot is pinned or starred by default.
- The vault is a list of logins, not a list of env vars.
- The brain runs the Claude CLI and holds the GitHub sign-in (`gh`), when an app needs one. Linked computers get everything through it.

## The look

Picked from three pictures. A hard black and white version with a pixel font was tried and dropped. Show a new look as pictures first and only push it after a yes.

The crew is the interface. They stand on a **pixel hill** across the top of the window (`ui/scene.js`): night with stars in dark mode, day with sun and clouds in light mode. From December to February it's under snow, with flakes (winter, nothing about Christmas). Click one to talk to it; that one gets bigger and its name goes on a white pill. Sections are wooden signposts between them. A pinned bot stands in a big see-through square. At the right end: the computer's name, search, apps and settings.
Below, everything is calm: a header with the bot's name and three tabs (Chat, Routines, Bot settings, which holds Setup, Knows and Files), and the chat. No side panel: there was one, and it went.
The chat is boxes: the user's on the right in the bot's colour, the bot's on the left in `--tile`. No dates between messages, the time is in a message's menu. A small copy of the bot stands next to its newest reply.

Rules: neutral greys from the variables at the top of `app.css`, thin lines in `--ring`, corners from `--r`. Selected is a step lighter (`--tile`), the main button is `--ink`. Colour belongs to the hill, the crew and the user's messages. Gabarito for names and titles, Onest for the rest. No gradients or glows; the only pixels are the hill and the crew. Sentence case, plain words, no labels in capitals.
First run (`start` in `ui/forms.js`): the same hill, bigger and empty. Guv walks out, asks your name, calls the others in, and what you say eats your time decides who gets hired.

## How the code works

Go, no web framework, everything vendored. `api.go` serves the UI and a JSON API on 127.0.0.1 with a token; the window (WebView2, or WKWebView in `mac/window.swift`) just shows it. State is JSON files plus one JSONL per chat (`store.go`); hold `S.Lock()` around `S`. Changes reach the window over `/api/events`.
`ui/` is plain JS modules with no build step. `$('div', { cls, onclick }, ...kids)` in `lib.js` makes DOM nodes. Nothing a bot writes ever becomes live HTML.
On a device, `away.go` forwards everything to the host, so the UI can't tell the difference. Work on a computer runs through `job.go` wherever it belongs.
The window of `Hench.dmg` is `mac/dmg.py` (green all year, no snowy one). `test/window/banners.py` draws its picture, `build.sh` packs it on a Mac.
The screen: `screen.go` has the tool and every rule, once for all systems. `screen_windows.go` is plain Go with COM calls by number, `mac/screen.swift` is a helper that starts when needed, stays ten minutes and speaks lines of JSON. `what` looks at a control before anything touches it.
The bot itself follows the real mouse on its own bit of hill, and never draws a pointer of its own (that flickered against the real one). `ui/stand.js` draws it as one strip of cells, the window saves that per bot (`/api/stand`), and both systems only cut it up. `ui/name.ttf` and `ui/sans.ttf` are the app's fonts as plain files for that.
Bots answer questions about Hench from its own code: `help.go` reads the words out of the settings in `ui/`, so a new `ln(...)` in `TABS` is known without writing it down anywhere. Their links like `[Settings, Devices](hench:devices)` open that place.
Reporting a bug is Settings, Report a bug (`bug` in `TABS`): it opens a filled-in issue on GitHub, or a bot writes it and posts it with `gh` after a yes. Only the version and system go along, never a computer's name.
Bots get Hench's tools over MCP when they run on the Claude CLI (`serveMCP` in `mcp.go`).

Traps that cost time before:
- Class names are global. `.in` is a text field, `.under` and `.above` are drag markers, `.on` is selected.
- Services want `http://localhost:PORT/oauth`, not 127.0.0.1, or they refuse the sign-in.
- GitHub's MCP server doesn't let apps register; use the `gh` token. Google needs the user's own client, and its `/mcp/v1self` address, because Hench can't answer the questions the other one asks. Vercel and Canva only let approved apps in.
- Go sends an empty list as `null`.
- The PC's window comes from the Mac mini, pages and events both. Anything about the PC itself (`/api/here`, `/api/update`) the window has to ask for.
- On a Mac a right click opens on press, so a `popover: 'auto'` menu closes on release. `menu()` closes itself instead.
- A private copy of this repo still updates itself, but every release check then needs a key (`gh` or Settings).

## Test and release

    export GOFLAGS=-mod=vendor
    go vet . && go test .
    go build -o /tmp/hench . && cd test/window && python3 run.py

`test/window/` clicks through the real window with Playwright and a pretend AI (`llm.py`). `pip install playwright && playwright install chromium` first. Each file prints PASS or FAIL lines and `FAILED: []` at the end. Pictures go to `/tmp/hench-pics`.

- `first.py` first run, `run.py` everything basic, `prompts.py` every card, `know.py` learning, vault, sections and pins, `status.py` the status line, `two.py` host and device, `frame.py` the Windows frame and small windows, `apps.py` connecting apps, `tour.py /tmp/hench new` a picture of every screen.

Every release starts with `.github/release.md`: how to get past macOS, big and with pictures.
To release: bump `version` in `main.go`, run `win/version` (see the top of its `main.go`), push to `main`. GitHub tests on a real Mac and a real Windows machine, then publishes. A push that only changes `.md` files builds nothing.

## Not tested, or known to be missing

- Signing in to Google, GitHub, Notion and the others against the real services. Only against a pretend one.
- Learning with a real model. A look back that fails is skipped, not tried again.
- The check on risky commands reads the command, not a script the bot wrote and then runs.
- The screen tool ran on GitHub's Mac (TextEdit) and Windows (Notepad). Not with a real model, several monitors, games or web pages. Shortcuts and buttons without a name aren't recognised as sending.
- macOS forgets its Accessibility and Screen Recording permission after an update, because the app isn't signed by Apple.
- Gmail can't send, only draft.
- The Mac app isn't notarized, the Windows one isn't signed.

## Keep this file true

Update it when a decision, the look, the structure or a trap changes. Not for every fix, and not as a diary. Keep it about this long.

Last updated for 0.1.0.
