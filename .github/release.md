# 🛑 ON A MAC? READ THIS FIRST

## macOS will say "Hench" Not Opened. Press **Done**, NOT Move to Trash.

![Three steps: drag Hench into Applications, press Done and not Move to Trash, then press Open Anyway in System Settings, Privacy & Security](https://raw.githubusercontent.com/carbongotfound/hench/main/docs/open-mac.png)

1. Open **Hench.dmg** and drag Hench into Applications.
2. Open Hench. macOS stops it. Press **Done**.
3. Open **System Settings, Privacy & Security**, scroll down to Security, and press **Open Anyway**.

You only do this once. It happens because Apple charges for checking apps, and Hench is free. The code is all here if you want to look first.

**Or skip all of it** and paste this into Terminal. It installs Hench without any of those popups:

    curl -fsSL https://raw.githubusercontent.com/carbongotfound/hench/main/install.sh | sh

Needs a Mac with an M1 or newer.

# On Windows

Run **Hench-Setup.exe**. If Windows says it protected your PC: **More info**, then **Run anyway**.


# What's new in 0.2.0

**Watch your bots work.** When a bot uses an app, you see a live picture of it right in the chat, with the bot standing next to the mouse. Click the picture to make it bigger. Press Esc twice on that computer to stop.

**Less asking.** Pick Careful, Relaxed or Full in Settings, Permissions, for everyone or per bot. On Full they just get on with it. A second AI looks at risky steps first, and buying always needs your yes. It's good, not perfect, so keep backups of what matters.

**Ask a busy bot something.** You get an answer right away and the job keeps going.

**Sign in without the AI seeing it.** When a website wants a login, a card asks for it. Hench types it into the page itself, and you can save it in the vault.

**Files open inside Hench.** Pictures, videos, PDFs, sound, text and code. Word and Excel still open in their own app.

**One yes updates all your computers,** from the next update on.

Smaller things:
- Bring the memory of another AI over to a single bot, rules included.
- One click always switches bots. Renaming is in the right click menu now.
- Bots know which message you replied to, also when it's only a file.
- On a Mac, the icon opens Hench also while a bot is using that Mac.
- What you were typing stays with its bot when you switch or restart.
- Right click works in the Windows window: copy, cut, paste, and copy a link.
- Macs keep the permissions you gave Hench when it updates. You may have to allow them once more this time.
- When your main computer can't be reached, Hench says which half is off and can start Tailscale for you.
- How full your Claude plan is has its own Usage tab next to each bot.

Known problem: on macOS 15, signing in to a website through Chrome may not work, because the page stays empty for Hench. Safari and Firefox are fine.
