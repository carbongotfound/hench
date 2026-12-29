# Working on Hench

For any AI agent that picks this up. Read this first, then `ROADMAP.md` for what's next, and `README.md` for what the app does and which file does what. The code is small on purpose, so read it too.

## Who it's for

Anyone with a Mac or a Windows PC, one computer or several. The setup to keep in mind: a Windows PC at 1920x1080 with a Mac mini as the brain, linked over Meshnet or Tailscale. Every install watches this repo's releases, so **a push with a new version is offered to everyone within the hour**. Don't push something you haven't tried.

**Where the newest code is:** the branch `next` of the private `carbongotfound/hench-test`. `main` here only holds what's released, and only goes forward when the maker says so. Start your own branch from `next` and say which files you're in: two agents on one branch overwrite each other. Commits are in the maker's name, without a co-author line.

When you report back: short and blunt, say plainly what wasn't tested, and show pictures of UI changes. Never use em dashes or en dashes, in chat or in the app.

## Decided (don't undo these)

- **It has its own look and must not look like Grok Bot.** No Grok names, logos or characters. No left rail of avatars, no floating name pill, no side panel with a giant mascot, no banner page, no grey rounded cards.
- **Never show tokens** or token counts anywhere. Saving them still matters a lot, just silently. The Usage tab next to Bot settings shows how full the Claude plan is in percent, the same for every bot, and from 80% on a line above the message box warns, which Claude Code sends along with its answers (`plan.go`).
- Quiet, neutral UI. Colour belongs to the hill, the mascots and the user's own messages, never to buttons, cards or prompts.
- Mascots are friendly pixel blobs. No animals, no robots, nothing glossy or "AI looking". Names: Guv, Snoop, Kludge, Blurb, Smudge, Budge, Noggin, Whim.
- Sounds are soft and only for the first run, a finished job and a bot that needs you (`ui/sound.js`). Real recordings, never synth beeps. Settings, General has the volume, and also the name, updates and Quit: no tabs of their own.
- Versions started over at 0.1.0 for the launch, so 0.1.0 is newer than any 2.x still running somewhere (`alreadyRunning` in `update.go`).
- An update always needs one yes, on any computer, and that's enough for all of them. The window asks, waits for the bots to finish, then the main computer restarts first (`updateNow` in `ui/app.js`, `afterBots` in `update.go`). Linked ones follow the version it runs by themselves, also without a window or after being off (`follow`), but never to one that's newer than the main one's. If one fails, the popup says which and why. What the main one said before it started again never counts (`mainNext`).
- One update a week, with the new things and the small fixes together, and none in a week with nothing worth it. What crashes, loses files, stops installing or updating, or is a security hole goes out the same day.
- What's new pops up only for changes people notice, every three days at most (`ui/news.js`). Most versions get no entry.
- On a Mac it puts itself in the Dock once (`intoDock`), because it keeps running with the window closed.
- It has to work with one computer and nothing else. Linking is extra.
- No voice for now. A button for the dictation of Windows and macOS was tried and dropped because it's bad; if it comes back, then with a Whisper model the user picks and downloads. No computer of the bots' own, no Share button. Little RAM and disk (about 20 MB RAM for the Go side).
- Bots just get on with it, and there are levels (`level` in `consent.go`, Settings, Permissions, or per bot): Careful asks before sending, deleting for good, risky commands and buying; Relaxed sends by itself; Full asks for nothing but buying and what's marked `hard` (wiping a drive, who gets into the computer, keys that leave the computer). Not even then if the user already said so. Buying always needs a clear yes.
- **What only looks never asks, at any level** (`looks.go`): names, sizes, searches, logs, also inside `find -exec`, `xargs`, loops and `$( )`. A command is split up the way sh or PowerShell does it, the parts known to only look come out, and `weigh` judges the rest by its words. What it doesn't understand stays in, so it can only take a question away. `rm` of things right in the temp folder counts as looking too (`scraps`), not deeper and nothing with a `*` or a variable. What was moved in there from elsewhere (`movedTo`) goes to the check again. Opening what's *in* files with keys still asks. A false question gets fixed there with a line in `looks_test.go`, never with an exception for one folder.
- **Hench's own folder never asks**, whatever a bot does there. The passwords in it are encrypted, the one code that isn't gets blanked out of what a command prints (`job.go`), and a command that could change `config.json` or `bots.json`, which hold what bots may do, just gets a no (`ownLock`).
- A card for a command says in words what it does, worked out from the command itself (`plainly` in `consent.go`), never from the bot. What the bot says it's doing stands under it, marked as that. The command is behind "Show the command".
- With Full, the cheap model at low effort judges each step that could destroy something or harm the computer (`check.go`), **never sending or posting**. It first says what the step does (LOOKS, OWN, ASKED, MINOR or HARM) and only HARM stops it. Then the bot's own model looks too, and **it takes both to stop a step**. They get the user's own words, what the bot did, the step, the script it runs, `git status`, and what would be deleted, how old it is and what's in it (`aims`), all looked up by Hench. **Never what the bot says about it**, or anything it read: a tricked bot argues well. A no goes to the bot, which finds another way; after three in one job, or without an answer, the user gets a card. **No rules for single apps or languages**: when it's wrong, add the case to `TestCheckForReal` and fix the question, not a list.
- What the words alone don't tell (`maybe` in `consent.go`), like an app saying its tool *could* change things, is looked at by the check first, with Relaxed too. A card only comes when it sees harm. Never call that a delete.
- When another agent or a program waits for a yes in a terminal (tmux), the bot answers it itself and doesn't hand it to the user, with Relaxed too. The bot hears that when it looks there (`seesPane` in `tools.go`), because its base instructions have no room left (`TestPromptSize`). The check then gets what's really on that screen and the scripts named there (`question` in `check.go`), and is told to say no to what's cut off. **Two things never go and no model is asked** (`never` and `picksOn` in `check.go`): a yes to something that can't be seen, and an option that stops the other program from asking again. Hench works out itself which option the keys pick. Haiku and Opus both let those through on 29 December 2026. With Full a no from it goes to the bot, with Relaxed it's a card that shows the question. Careful always gets that card. A no never asks. What a bot types into another terminal is judged like a command it runs. Only tmux can be read, not screen or zellij.
- A card never holds up a job. After 45 seconds without an answer the bot does the rest, the card stays, and a late yes still does it, once (`parked` in `tools.go`).
- Bots can use the apps on a screen (from the user's own Reach and reach-mac). Asked once for all computers, then Settings, Permissions. On a Mac that lacks macOS's own two switches a card shows both, opens them there and goes on by itself once they're on (`letMac` in `screen.go`). A job on a screen ends with a picture in the chat. Never Hench's own window, never typing in a terminal, never a password box (only Hench itself fills those, next line), and a button called Send, Buy or Delete asks like anything else.
- Signing in to a website is a card (`login.go`, `do=login` of the screen tool): the user types email and password there, **Hench types them into the page and the AI never gets them**. A toggle saves them in the vault for that website, or they're gone with the job. With full autonomy a bot gets a code that went to the user's email itself, below that it's a card, and what the user said about it in the chat or the bot's instructions goes before both (`mayMail`). Codes are never kept, captchas stay the user's, and sites about money are refused. The website is what the browser says it is, for the page of the box and every page around it (`siteFor`), looked at again right before typing (`fill`). Not certain, not the same, not a known browser: nothing gets filled in. Never loosen that to make a site work. Logins saved this way don't go to commands (`Key.Login`).
- The pointer travels to what a bot touches in a wide, lopsided arc, a bit different each time and for each bot, goes slightly too far and settles (`trip` in `screen.go`, `glide` in `mac/screen.swift`). Short text is typed at a speed one can follow. That's for watching, **not to pass for a person**: no made-up pauses before clicks or typos. A drag stays straight, it may be a drawing.
- After a click or typing the app's window is compared with just before (`still` in `screen.go`), on that computer, nothing kept. If nothing changed the bot hears that instead of "ok".
- While a bot is in an app you can watch (`watch` in `screen.go`, `drawEye` in `ui/app.js`): two small pictures a second of that app's window, never the whole screen, with the bot standing by the pointer. The window asks for each one, so nothing is taken when nobody looks, and nothing is kept. It goes as soon as the bot does something without the screen (`exec` in `tools.go`). The mouse is drawn exactly where it is over there, the bot next to it, whole. A click on the picture makes the same card big (`widen`) with sharper pictures, another click, Esc or Close makes it small. No real full screen, that was tried and dropped. Videos still have it: on Windows the frame has to help (`full` in `plat_windows.go`), the page alone only fills the window.
- Pictures, video, sound, PDFs, text and code open inside Hench (`KINDS` and `inside` in `ui/app.js`). Word, Excel, zip and whatever won't play open in their own program, and that's one click away for the rest too.
- A bot looks at a picture file by reading it (`see` in `tools.go`), not by opening it on the screen.
- Esc twice on the computer a bot is using stops the job, and the bots waiting on it (`brake` in `screen.go`). The bot's own Esc doesn't count.
- Bots may change their own instructions when told to, without a card. A bot that makes a new bot has to give it a short label and real instructions, or it isn't made (`tBot`).
- A bot stays with a slow job and says when it's finished, without being asked (`wait` in `tools.go`). A message sent meanwhile gets its answer right away. That's a call of its own next to the job (`aside.go`), because a message only reaches a working bot when a tool finishes, and then the bot still has to stop for it. Telling it to answer first was tried three times and wasn't enough. The job hears what was asked and answered. What only adds to the job goes to the job.
- Every bot learns by itself and knows its own things. Quietly: nothing under a message says so, it shows under Knows.
- A memory from another AI comes in per bot (Knows, Bring) or for all of them (Settings, Bot): the user sends that AI a message and brings back the answer or its file (`bringMemory` in `learn.go` and `ui/forms.js`). Grok Bot has no export, so there's nothing to connect to. Lines under RULES go into the bot's instructions, since facts are only looked up when they fit.
- A bot helps like someone who knows the user: it looks at their real situation, says what's wrong and what shows it, and does the next step itself. No lists of tips, no homework, and no asking for what the chat already says. What its tools found goes along with the next messages for three hours (`foundOf` in `brain.go`), or it forgets between two lines. A vague message gets the memories that fit what the chat is about (`memoryFor`), since "help me man" matches nothing by itself, and a chat is only folded into a summary once it's long (`compactAt`). Those limits were half as big or less, and bots missed what the user meant. A message sent while it works adds to the job and never replaces it. If a command is running, it goes on in the back (`slow` and `going` in `tools.go`), the bot answers right away and picks up the result after. Only Stop stops a command. A bot that another one messages sees its own chat, so "tell me when it's done" works, and it hands over only what's meant for the other (`TestHandsOverOnlyItsPart`). `HENCH_TALK=sonnet go test -run TestTalkForReal -v` replays a chat that went wrong, with the real AI.
- The status line says what the bot is doing in its own words ("Checking pc specs"), never the command.
- Pinning makes a big square. No bot is pinned or starred by default.
- The vault is a list of logins, not a list of env vars.
- The brain runs the Claude CLI and holds the GitHub sign-in (`gh`), when an app needs one. Linked computers get everything through it.

## The look

Picked from three pictures. A hard black and white version with a pixel font was tried and dropped. Show a new look as pictures first and only push it after a yes.

The crew is the interface. They stand on a **pixel hill** across the top of the window (`ui/scene.js`): night with stars in dark mode, day with sun and clouds in light mode. From December to February it's under snow, with flakes (winter, nothing about Christmas). Click one to talk to it; that one gets bigger and its name goes on a white pill. Sections are wooden signposts between them. A pinned bot stands in a big see-through square. At the right end: the computer's name, search, apps and settings.
Below, everything is calm: a header with the bot's name and four tabs (Chat, Routines, Bot settings, which holds Setup, Knows and Files, and Usage), and the chat. A beta says BETA next to the name, the only capitals there are. No side panel: there was one, and it went.
The chat is boxes: the user's on the right in the bot's colour, the bot's on the left in `--tile`. A message from another bot stands on the user's side too, with that bot's face and name over it, but in `--tile`: the colour is only for the user's own words. What's typed, attached or being replied to stays with its bot when you switch, also after a restart (`drafts` in `ui/app.js`). No dates between messages, the time is in a message's menu. A small copy of the bot stands next to its newest reply.

Rules: neutral greys from the variables at the top of `app.css`, thin lines in `--ring`, corners from `--r`. Selected is a step lighter (`--tile`), the main button is `--ink`. Colour belongs to the hill, the crew and the user's messages. Gabarito for names and titles, Onest for the rest. No gradients or glows; the only pixels are the hill and the crew. Sentence case, plain words, no labels in capitals.
First run (`start` in `ui/forms.js`): the same hill, bigger and empty. Guv walks out, asks your name, calls the others in, and what you say eats your time decides who gets hired.

## How the code works

Go, no web framework, everything vendored. `api.go` serves the UI and a JSON API on 127.0.0.1 with a token; the window (WebView2, or WKWebView in `mac/window.swift`) just shows it. State is JSON files plus one JSONL per chat (`store.go`); hold `S.Lock()` around `S`. Changes reach the window over `/api/events`.
`ui/` is plain JS modules with no build step. `$('div', { cls, onclick }, ...kids)` in `lib.js` makes DOM nodes. Nothing a bot writes ever becomes live HTML.
On a device, `away.go` forwards everything to the host, so the UI can't tell the difference. Work on a computer runs through `job.go` wherever it belongs.
The window of `Hench.dmg` is `mac/dmg.py` (green all year, no snowy one). `test/window/banners.py` draws its picture, `build.sh` packs it on a Mac.
The screen: `screen.go` has the tool and every rule, once for all systems. `screen_windows.go` is plain Go with COM calls by number, `mac/screen.swift` is a helper that starts when needed, stays ten minutes and speaks lines of JSON. A second copy of it only takes the live pictures (`eye` in `plat_unix.go`), or watching would freeze while the first one types. `what` looks at a control before anything touches it.
The bot itself follows the real mouse on its own bit of hill, and never draws a pointer of its own (that flickered against the real one). `ui/stand.js` draws it as one strip of cells, the window saves that per bot (`/api/stand`), and both systems only cut it up. `ui/name.ttf` and `ui/sans.ttf` are the app's fonts as plain files for that.
Bots answer questions about Hench from its own code: `help.go` reads the words out of the settings in `ui/`, so a new `ln(...)` in `TABS` is known without writing it down anywhere. Their links like `[Settings, Devices](hench:devices)` open that place.
Reporting a bug is Settings, Report a bug (`bug` in `TABS`): it opens a filled-in issue on GitHub, or a bot writes it and posts it with `gh` after a yes. Only the version and system go along, never a computer's name.
Bots get Hench's tools over MCP when they run on the Claude CLI (`serveMCP` in `mcp.go`).

Traps that cost time before:
- A bot is a `span` that sticks out of its own box, by more or less depending on the screen's scaling. A rule like `.x span { overflow: hidden }` slices it. `whole.py` finds those.
- Class names are global. `.in` is a text field, `.under` and `.above` are drag markers, `.on` is selected.
- Services want `http://localhost:PORT/oauth`, not 127.0.0.1, or they refuse the sign-in.
- GitHub's MCP server doesn't let apps register; use the `gh` token. Google needs the user's own client, and its `/mcp/v1self` address, because Hench can't answer the questions the other one asks. Vercel and Canva only let approved apps in.
- Go sends an empty list as `null`.
- The PC's window comes from the Mac mini, pages and events both. Anything about the PC itself (`/api/here`, `/api/update`) the window has to ask for.
- What the user writes while a bot works goes in as **a message of its own** (`hear` in `brain.go`): Claude Code takes it on its open input, for the others Hench puts it behind the last tool's result. It used to travel inside a tool's result, where a careful bot takes it for a trick and ignores the user. Only Codex still gets it like that, with `userCode` in front, which is cut out of everything a tool finds.
- macOS shows one permission popup at a time and drops the next, so `allow` in `mac/screen.swift` clears the old one. Only that popup comes up: Hench never opens the settings itself, the popup's button does. A running program never hears that the screen was allowed, so that is asked in a new one each time.
- macOS ties a permission to the app's signature. Every Mac build is signed with the same certificate of our own (`HENCH_CERT`, a secret on GitHub, made once by `mac/certificate.sh`), or everyone's switches still look on after an update and count for nothing. Never release without it: the build stops when it's missing. It doesn't help against the "not opened" warning.
- Chrome and Firefox on a Mac show a page's controls only after `AXEnhancedUserInterface` is set (`roots` in `mac/screen.swift`). What an app says has the keyboard isn't always true there, a popup of macOS can hold it, so filling in a login clicks the box first.
- macOS doesn't always list an app that asked. So `Guide` in `mac/screen.swift` floats next to the settings with Hench's icon to drag into the list. macOS then wants the user's password.
- An update waits in `/Applications/.hench-new`. As `Hench.new.app` next to it, macOS took it for another app and listed that name.
- On a Mac a right click opens on press, so a `popover: 'auto'` menu closes on release. `menu()` closes itself instead.
- The Windows window has no right-click menu of its own (WebView2 has it switched off). Copy, cut, paste and copying a link are made in the page (`contextmenu` in `ui/app.js`).
- A private copy of this repo still updates itself, but every release check then needs a key (`gh` or Settings).

## Test and release

    export GOFLAGS=-mod=vendor
    go vet . && go test .
    go build -o /tmp/hench . && cd test/window && python3 run.py

`test/window/` clicks through the real window with Playwright and a pretend AI (`llm.py`). `pip install playwright && playwright install chromium` first. Each file prints PASS or FAIL lines and `FAILED: []` at the end. Pictures go to `/tmp/hench-pics`.

- `whole.py` that nothing cuts a bot off, on any screen at any scaling, `first.py` first run, `run.py` everything basic, `prompts.py` every card, `know.py` learning, vault, sections and pins, `status.py` the status line, `mac.py` macOS's switches on a linked Mac, `login.py` the login card, `two.py` host and device, `frame.py` the Windows frame and small windows, `apps.py` connecting apps, `files.py` files that open in the window, `drafts.py` drafts and messages between bots, `menus.py` the right-click menus of the Windows window, `tour.py /tmp/hench new` a picture of every screen.

Every release starts with `.github/release.md`: how to get past macOS, big and with pictures.
To release: bump `version` in `main.go`, run `win/version` (see the top of its `main.go`), push to `main`. GitHub tests on a real Mac and a real Windows machine, then publishes. Betas (`0.2.0-beta.1`) are for the maker's own computers only: push them to the branch `beta` of the private `hench-test`, never to this repo, and keep that one private. A computer looks there once a beta was installed on it by hand, with the `gh` sign-in of the main computer (`followBetas`, `newestOf` in `update.go`). New things go through a beta first, then the same code goes to `main` without the ending. A linked computer follows its main one. A push that only changes `.md` files builds nothing. The private repo has few free minutes and a Mac eats them ten times as fast: test here first, then one run per beta. For betas and tries on a real Mac or Windows PC there's the branch `tests` of the public repo, free, with its own workflow: it makes no release there, and the built apps are encrypted, so nobody else gets a beta. The maker then runs `mac/beta.sh` with the number of that run on the Mac that has the certificate, which unlocks it and releases it in `hench-test`. A version that's out already is skipped without a word on `main`, so look at what the release holds before saying what's in it. Never in the repo of another project, GitHub doesn't allow that.

## Not tested, or known to be missing

- Signing in to Google, GitHub, Notion and the others against the real services. Only against a pretend one.
- How bots talk with a real model since `foundOf` came in (`TestTalkForReal`).
- Learning with a real model. A look back that fails is skipped, not tried again.
- Watching a bot ran on GitHub's Mac (TextEdit) and Windows (Notepad), never yet over a real link between two computers. Open menus are windows of their own and don't show in it.
- The safety check got 26 of 28 with the real Haiku and Opus on 29 December 2026 (`HENCH_CHECK=haiku go test -run TestCheckForReal -v .` where Claude Code is signed in). The two misses are fixed rules in the code now. Below Full, only the command is read, not a script it starts.
- The screen tool ran on GitHub's Mac (TextEdit) and Windows (Notepad). Not with a real model, several monitors, games or web pages. Shortcuts and buttons without a name aren't recognised as sending.
- Gmail can't send, only draft.
- The Mac app isn't notarized, the Windows one isn't signed.

## Keep this file true

Update it when a decision, the look, the structure or a trap changes. Not for every fix, and not as a diary. Keep it about this long.

Last updated for 0.2.0.
