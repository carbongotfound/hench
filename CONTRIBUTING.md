# Helping out

Hench is made by one person, so any help counts. You don't have to write code.

## Found a bug?

In Hench: **Settings, Report a bug.** It fills in the version and system for you, or a bot writes it up. You can also [open an issue](https://github.com/carbongotfound/hench/issues/new) yourself. Say what you did, what happened, and what should have happened.

Everyone can read an issue, so leave out names, passwords and private chats.

**Found a security hole?** Open an issue that only says you found one, with no details, and you'll get a private way to send the rest.

## Got an idea?

Check [the roadmap](ROADMAP.md) first, it may be on there. If not, open an issue and say what you were trying to do, not only the button you want. A few things are decided and won't change: they're under "Decided" in [AGENTS.md](AGENTS.md).

## Want to change the code?

Small fix? Just send a pull request. Anything bigger, open an issue first, so you don't build something that won't fit.

You need Go 1.27, nothing else. On Linux it runs too, but only for testing.

    git clone https://github.com/carbongotfound/hench
    cd hench
    export GOFLAGS=-mod=vendor
    go build -o hench . && HENCH_DATA=/tmp/hench-try ./hench

In PowerShell:

    $env:GOFLAGS = "-mod=vendor"; $env:HENCH_DATA = "$env:TEMP\hench-try"
    go build -o hench.exe .; .\hench.exe

`HENCH_DATA` gives it an empty folder of its own, so your real bots stay out of it.

Before you send it:

- `go vet . && go test .` passes. The tests that click through the window are in `test/window/`, and [AGENTS.md](AGENTS.md) says how to run them.
- One thing per pull request, as small as it gets. Match the code around it.
- It looks different? Add a before and after picture.
- Say what you didn't test. "I don't have a Mac" is fine, not saying it isn't.
- Leave the version in `main.go` alone. A new one goes out to everybody.

**Used an AI to write it?** Fine, Hench was built with one. Point it at `AGENTS.md`, read what it wrote, and try it yourself before you send it.

What you send in is under the same [MIT license](LICENSE) as the rest.
