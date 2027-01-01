<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/portty-title-logo-dark.png">
    <img src="docs/portty-title-logo.png" alt="Portty" width="400">
  </picture>
</p>

Portty is a macOS terminal with remote access over Tailscale. It also opens SSH terminals and files on your servers, and it shows, and can control, another Mac's screen.

## Install

Portty needs a Mac with Apple silicon and macOS 14 or later.

1. Download the DMG from https://portty.app, open it, and double-click Portty. Click **Open** when macOS asks. If an older Portty is installed, choose **Replace**. Portty installs itself in Applications, keeps your running sessions and moves the DMG to the Trash. Pre-release (rc) builds install the same way. Don't drag Portty to Applications while it is running: the copy fails because its background service is in use.
2. In Portty, choose **Portty ▸ Install Command-Line Tool…** to use `portty` in Terminal and other apps. Inside Portty it already works.

## Use It From Another Mac

1. Install Portty on both Macs.
2. Sign both Macs in to the same Tailscale account.
3. On the first Mac, turn on Share for a session (the Share button in the toolbar, or `portty share <session>`).
4. On the second Mac, open it from **Other Macs** in the sidebar, or run `portty attach <host>:<session>` in any terminal.

Other Macs lists only Macs signed in to your own Tailscale account. A Mac shared into your tailnet from another account is not listed, and Portty refuses to connect to it by name.

Any device signed in to your Tailscale account can also open the session's link in a browser, with full control. A device on a different Tailscale account gets a refusal page, even with the link. Treat the link like a password. Turning Share off disconnects everyone.

**Desktop (other Mac).** If another Mac has Always-available desktop turned on in Settings (under Sharing), its **Desktop** row appears first in its group in the sidebar. Click it to open that Mac's screen in a tab. Click the picture to control it: the label at the top right then reads *Controlling*, and every key goes to that Mac, including Cmd+Q, Cmd+W and Cmd+C. Press Ctrl+Option+Cmd+Shift+Return, click outside the picture or switch tabs to get Portty's shortcuts back. In control mode, Cmd+V pastes the text on your own clipboard into the other Mac, and Cmd+C copies on the other Mac only. Your Mac keeps its system shortcuts, such as Cmd+Tab and Cmd+Space; use Send Keys for those. A Desktop tab disconnects about 2 minutes after Portty's window is hidden, so the other Mac's display can sleep, and it reconnects when you show the window. The first time, macOS asks whether Portty may find devices on local networks. Choose Allow. A small speaker mark on the Desktop tab shows while its sound is on.

**Desktop (always available, any browser).** Turn on **Always-available desktop** in Settings, under Sharing, on the Mac you want to reach. Portty then keeps a background service running under macOS's launchd, so the screen stays reachable with Portty quit, after a restart of Portty and after an upgrade. Choose **Copy Link** and open it in Chrome or Safari on any device signed in to your Tailscale account; the link can control that Mac, so treat it like a password. In a browser, Ctrl+Option+Cmd+Return gives the keyboard back, and the bar has **View Only**, **Send Keys**, **Clipboard** and **Full Screen**. Send Keys sends shortcuts your own Mac would keep, such as Cmd+Tab, Cmd+Space, Mission Control, Previous Space and Next Space. From v2.1 the other Mac reports its own keyboard shortcuts, so each item sends the keys set on that Mac (for example Ctrl+Cmd+Left if Move left a space was changed there), shows them next to its name, and is greyed out with *Turned off on this Mac* when that shortcut is off. A change made in System Settings applies at the next connect. Macs on v2.0.x get the macOS default keys. The clipboard is never synced on its own: choose **Clipboard ▸ Copy from Mac** or **Paste to Mac** each time. A display up to 3840 pixels wide, such as a 3440 x 1440 ultrawide, streams at its native width, with the bitrate scaled to the larger picture. macOS asks you, at that Mac, to approve Screen Recording and Accessibility (**Set Up Permissions…** in Settings), and Screen Recording again about once a month. While the Mac is plugged in, Portty keeps it from sleeping on its own, though the display may still sleep; closing the lid or choosing Sleep still puts it to sleep, and nothing can wake it from here. If the background service stops running under macOS's control, Settings shows **Needs repair** with what to do, and the desktop is then reachable only while Portty is open.

**Zoom (Mac browser).** Pinch on the trackpad over the picture to zoom around the pointer, or use the bar's Zoom Out, Zoom In, **Fit** and **1:1** (actual size). In View Only, Cmd+= / Cmd+- / Cmd+0 also zoom and fit; in Control those keys go to the other Mac. While zoomed in Control, rest the pointer at an edge of the picture to pan toward it, or Option+scroll; a plain scroll still scrolls the other Mac. In View Only, scroll or drag to pan.

**Share Desktop (guests).** Choose Share Desktop… from Portty's menu bar item or from Settings to get a link that anyone on your tailnet can open in a browser. Each person waits at an **Admit** prompt on your Mac that names them, can only watch until you turn on **Allow control** (and **Allow clipboard**) for them in the **Watching** list, and can be disconnected at any time; **Stop Sharing** ends every link at once, and so does quitting Portty. Your Mac shows a notice when someone asks to join, joins or leaves, and the menu bar icon shows while a share is on. Joins, leaves and control grants are also written to a local log on your Mac. If your tailnet uses access rules, a guest's device must be allowed to reach your Mac on tcp/7444 (the page and its signalling) and udp/7444 (the desktop picture), otherwise the guest sees Can't reach this Mac. Ask the tailnet admin to allow it.

**Sound and unlock.** Sound from the other Mac starts muted every time you open its desktop. Choose Unmute, or tap it on an iPhone, to hear it. The Mac sends sound to everyone watching, including people you share with, and muting only silences your own device. If the other Mac is locked, a viewer signed in to your own Tailscale account shows an Unlock This Mac box: type the Mac's password and choose Unlock. The password is sent once, over the encrypted connection, and is never saved or logged. Unlock allows one try about every 5 seconds and pauses for 15 minutes after 3 failed tries. Each try can check the password at the Mac twice, because Portty types it once more if the Mac is still locked, so the pause comes after at most six checks at the Mac. After you unlock a Mac from here, it locks itself again about 30 seconds after you disconnect, unless someone used its own keyboard or mouse. People you share with can hear the sound but can never unlock the Mac. If your connection is too slow, the picture may freeze and a Slow connection notice appears.

## Use It From Your iPhone

Open a shared session's link in Safari on an iPhone signed in to the same Tailscale account. The view fits the phone, adds a key bar (Esc, Tab, Ctrl, arrows, `|`), and pinch changes the font size. Add it to the Home Screen to open the session full screen. It picks up again after the phone sleeps or changes network. Step-by-step: [docs/launcher-app.md](docs/launcher-app.md).

**Desktop (iPhone).** Open the always-available desktop link in Safari on an iPhone signed in to the same Tailscale account, or from its Home Screen icon. Tap **Tap to Start** once to begin the picture; sound starts muted, so tap **Unmute** in the bottom bar to hear it. One finger moves the pointer like a trackpad, a tap clicks, a double-tap double-clicks, press and hold right-clicks, tap then drag drags, and two fingers scroll. Pinch zooms up to 5x and a two-finger double-tap fits the screen again. **Show Keyboard** opens the iPhone keyboard with a row of Esc, Tab, Ctrl, Opt, Cmd and arrow keys. **More** (the … button) holds Copy from Mac, Paste to Mac, Swap Ctrl and Cmd, and View Only / Control. Start drags away from the screen edge, because iOS uses an edge swipe to go back. If the other Mac is locked, the Unlock This Mac box works here too, also in landscape with the keyboard up. It picks up again after the phone sleeps.

## SSH Connections

Portty opens SSH terminals with the `ssh` that comes with macOS, to any server this Mac can reach, on your tailnet or not. Only sharing is limited to the tailnet.

1. In the sidebar, point at **Connections** and click the **+** beside it. Enter the host and choose how you sign in: **Automatic** (your SSH config, SSH agent and keys, then a password), **Key File** or **Password**.
2. Click the connection to open it in a tab. Right-click it for **Edit…**, **Duplicate…**, **Delete…** and **Open SFTP**.

The hosts in `~/.ssh/config` are listed too, and that file's options, such as ProxyJump, also apply to the connections you save. Portty never changes the file. At a new server `ssh` shows the key's fingerprint and asks first. If a server's key has changed, the connection stops with a warning, even if your config turns that check off. For a server on your own local network, macOS may ask whether Portty may find devices there: choose **Allow**, then connect again.

An SSH tab works like any other session. It keeps running when Portty's window is closed and through an update, and you can share it: whoever opens it has a shell on that server. What a server prints can't open files or `localhost` pages on your Mac. A Mac that still runs an older Portty doesn't have that protection when it shows an SSH tab, so update all your Macs.

**Reconnect.** When the connection drops, the tab says *SSH connection lost*, usually within a minute, and keeps its text. **Reconnect** starts a new shell below it, from any Mac, browser or iPhone that shows the tab. What ran in the old shell isn't brought back.

**Saved sign-ins.** Nothing is saved until you say so. After a sign-in that worked, Portty offers to save the password or the key's passphrase in the Keychain on this Mac. To be offered the private key as well, set **Offer to save** to **Passwords and Key** in the connection's settings. A saved sign-in is used only for the same user, host, port and jump host, and one-time codes are never saved. To remove it, choose **Edit…**, then **Remove…**. Hosts that are only in `~/.ssh/config` get no offer; save a connection for them instead.

## Files on a Server

Right-click a connection and choose **Open SFTP**. The tab shows this Mac on the left and the server on the right. It is never part of a share.

- **Copy.** Use **Upload** and **Download**, drag between the two sides, or drop files from Finder. If a name is taken, Portty asks: **Replace**, **Skip** or **Keep Both**. If a copy is cut short, the old file stays as it was. Some servers can't swap a file in one step, and there Portty says so before it replaces one. After **Reconnect**, **Retry Failed** copies the unfinished files again from their beginning. Links inside a folder are skipped and listed.
- **Arrange.** Right-click for **New Folder**, **Rename**, **Move…** and **Permissions…** (on the server). This Mac's items have **Move to Trash**. **Delete…** on the server can't be undone; Portty counts the items and asks first.
- **Open.** Double-click an image, a PDF or a Markdown file to preview it, up to 20 MB. A text file opens in Portty's editor, and **Save** uploads it. To change a Markdown file, right-click it and choose **Edit**. The editor takes UTF-8 text up to 500 KB. It has find and undo, but no replace and no colours.
- **Edit in another app.** Right-click a file and choose **Open in TextEdit**, or whichever app your Mac uses for text. You can pick another one in **Settings ▸ General ▸ App for server files**. Each save there uploads the file. TextEdit also saves by itself while you type, so unfinished changes are uploaded too.

If the file changed on the server since you opened it, Portty asks before it overwrites anything. An edit that couldn't be uploaded stays on this Mac: **Details…** at the bottom of an SFTP tab lists it, with **Upload**, **Save a Copy…** and **Discard…**.

**Avoid editing a file while somebody else changes it.** Portty looks at the file right before it replaces it, but what another program writes in that last instant is lost. **Use Portty's own editor for files with passwords.** Other apps leave traces on your Mac; TextEdit, for example, keeps versions of a document.

A copy gets the time of the copying, and a file you replace belongs to you afterwards. Saving an edit keeps the file's permissions, but not its access lists, extended attributes or hard links. A file that belongs to somebody else, or is in a folder you can't change, can only be written into: Portty asks first, and if the connection drops meanwhile, the file on the server is cut short until you save again. Your text stays on this Mac.

## iCloud Sync

Your Macs can share one list of connections. It is off until you turn on **Settings ▸ General ▸ Sync connections with iCloud** on each Mac, with the same Apple Account.

**What is shared:** the names, server addresses, user names, key file paths and sign-in choices of your saved connections. Apple encrypts them on the way and on its servers, but by default it also holds the keys, so Apple could read them. Portty adds no encryption of its own.

**Passwords and keys are never in that list.** They stay on this Mac unless you turn on a switch such as **Sync password with iCloud** in a connection's settings, one connection at a time. Then that sign-in goes through iCloud Keychain, which Apple says is end-to-end encrypted. iCloud Keychain must be on on each Mac, and Portty can't check that.

**What stays on its Mac:** known hosts, `~/.ssh/config`, key files, edits that aren't uploaded, the last folders you opened and Portty's settings.

- Changes travel while Portty is open; its window may be hidden. iCloud decides when they arrive. Portty can't see that, so **Status** only says when the last change from another Mac came in.
- If you edit a connection on two Macs before they sync, the newest edit wins and the earlier one is lost. A deletion always wins, with one exception: a Mac that has its own private key for the connection keeps it and asks you.
- A connection that both Macs had before shows twice. Delete one of the two.
- Turning sync off leaves each Mac its list. **Remove from iCloud…** takes the shared copy away and turns sync off on your other Macs too, each when it next hears from iCloud; sign-ins in iCloud Keychain aren't removed by it.
- To take a sign-in back, turn its switch off and choose **Turn Off Here** or **Remove for All Macs**.
- Without iCloud, or if your organization blocks it, your connections work as before on this Mac.

## Preview Files

- Run `portty open <file>` in any Portty session to show an image, SVG, PDF or Markdown file in a preview tab beside the terminal. It works in remote sessions and browser viewers too: the file travels over the session's own connection.
- Cmd-click a file path a program printed in the terminal to preview it. Portty resolves relative paths against the directory the shell was in when the path was printed.
- Neither works in an SSH tab. To look at a server's files, use [Open SFTP](#files-on-a-server).

## Open Remote localhost Links

In a session from another Mac, Cmd-click a `localhost:PORT` URL the remote Mac printed, such as a dev server. Portty asks once per Mac and port, then opens the page in your normal browser through the tailnet. Only ports you approved, and that the session actually printed, can be reached. Links to localhost don't open from an SSH tab.

## Updating

Portty checks GitHub for new releases and offers them in the app. Choose **Update** in the banner: Portty downloads the new version, verifies it, replaces itself in Applications and restarts. If Portty can't replace itself from where it is running, it says so (for example, move it to the Applications folder first), and if the install doesn't start it shows the verified download in Finder: open it, then double-click Portty in the window that opens. Upgrading keeps your sessions: the new background daemon takes over the running shells and their history, and connected viewers carry on by themselves. An open desktop page in a browser on your own account reloads itself once onto the new version. If that takeover fails, the old daemon keeps serving and Portty asks before restarting anything that would end a session.

**An update from v2.1.0 or v2.0.x can end in Finder.** If Portty says that it couldn't start the installer, the download is shown in Finder: double-click it, double-click Portty in the window that opens, then choose **Open** and **Replace**. Your sessions keep running. macOS may also say that "Portty.app" is damaged. Nothing is damaged: choose **OK** and go on.

Copies older than v2.0 can't replace themselves. To move one to v2.0 or later, download the DMG from the [releases page](https://github.com/scottkw/portty/releases) and install it as in [Install](#install); your sessions are kept. Pre-release (rc) builds never check for updates, so move them the same way.

Releases are for Apple silicon Macs with macOS 14 or later, so each release holds one build. It is published as `portty-vX.Y.Z-darwin-arm64.dmg`, and the same file again as `portty-vX.Y.Z-darwin-universal.dmg`: the universal name is not a universal build, it is kept so copies of Portty from before v2.0 can still find the update.

## Known Issues

**A sign-in can stay in iCloud Keychain.** If you delete a connection on a Mac where iCloud Keychain is off, a sign-in you synced for it stays in iCloud Keychain, and Portty no longer shows it anywhere. Delete such a connection on a Mac where iCloud Keychain is on. If it has already happened, switch iCloud Keychain on there within 30 days, with Portty's sync on too, and Portty removes the sign-in.

**A password changed on the server is new on one Mac only.** Portty asks for it at the next sign-in and offers to save it, on that Mac. This is also so if the old one came from iCloud Keychain: to give the new one to your other Macs, turn on **Sync password with iCloud** again and choose **Use This Mac's**.

**Very long lists don't fit in iCloud.** Portty puts at most 1,000 entries or 128 KB there, deleted connections included. What doesn't fit stays on its Mac, and **Status** says *Partly synced*.

**Chrome may offer to save the Mac's password.** After you use Unlock in Chrome, it can show a Save password? bubble. Click **Never**. Chrome saves nothing unless you click Save, and Safari shows no such bubble. The field stays a password field on purpose, so that macOS protects what you type and screen readers do not read it out.

**Unlock covers a locked Mac you are still logged in on.** It does not unlock the login screen after a restart or with FileVault. It types the password as keys, so a password with a character a keyboard can't type, such as an emoji, must be typed at the Mac, and with Caps Lock on at the Mac it asks you to turn it off there first. Wrong tries count toward the Mac's own limit.

**A slow link can freeze the picture.** Portty lowers the picture size and rate to keep up and shows Slow connection to the viewer on the slow link. It may not show that on a very light picture over a link slower than about 200 kbit/s, and sharpness returns when the screen is still or the link improves.

**The picture is soft when Tailscale relays the connection.** If the two Macs can't connect directly, Tailscale sends the traffic through one of its relay servers, which carries only a few Mbit/s, and Portty lowers the picture to fit. `tailscale status` shows `relay` instead of `direct` for the other Mac. The usual cause is a network whose router gives every new destination a different outgoing port (`tailscale netcheck` reports `MappingVariesByDestIP: true`). A static-port outbound NAT rule for the Mac on that router, IPv6 on that network, or UPnP/NAT-PMP on either router usually lets the Macs connect directly.

**Another screen-sharing tool makes the picture blurry.** Running RustDesk or another screen-sharing tool on the same Mac at the same time as Portty's desktop makes Portty's picture blurry. Quit the other tool while you use Portty's desktop.

**Stray prompt lines after making the window narrower.** With a multi-line shell prompt (such as Powerlevel10k's two-line style), making the window narrower can leave copies of the prompt's top line in the scrollback. Wider, taller and shorter are fine. Each resize makes zsh redraw the prompt; narrowing wraps the prompt's lines, so the redraw starts one line too low and leaves the old top line behind. The lines are cosmetic and do not affect the session.

- Clear them with `clear` or Ctrl-L.
- Or use a one-line prompt. For Powerlevel10k, run `p10k configure` and pick the one-line style, or set it in `~/.p10k.zsh`.

## License

MIT. See [LICENSE](LICENSE).
