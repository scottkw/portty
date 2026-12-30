# 32-01: notes, before the plan is finished

Tasks 1 and 2 are done. **Left: Task 3, the owner's visit.** No summary; STATE.md, ROADMAP.md and REQUIREMENTS.md untouched. SIGN-03 and REL-03 stay open until 32-12.

`plan_head_before: 5e21bc36fb7e423c64d3d19645fd70371bf18995` (also in `.git/worktrees/wt-3201/gsd-plan-head-before-32-01`, which goes when the worktree goes).

Commits: `4f55faf4` (failing tests), `37f8c9d4` (the script, build.yml, TESTING.md), `53f392b6` (wording), `608ca6e3` and `a5134db9` (the rehearsal of part A), and the one with part C.

## What there is

- `scripts/replace-signing-secrets.sh FILE`: asks for the file's password, checks the file against `build/Portty.provisionprofile`, sends the password and then the file to the environment `release`, deletes the file. Works from any folder.
- `tests/replace-signing-secrets.test.sh`: 20 checks, run by build.yml.
- TESTING.md: the test in Section 2 (build-script 4, total 523), Category BV with M-288. **For whoever joins the branches:** both sides may have changed the total; count again. Its Section 4 row is there.
- In `spike/icloud/build/vm/p32/` (not in git): `on.sh GUEST`, `off.sh GUEST`, `vm.sh GUEST COMMAND`, `see.py`, `visit.sh GUEST` (the start for the owner), and `key`, the login key of `portty-v210`.

## What was found

- **The two signing secrets are in the repository, not in the environment `release`**, which exists and is empty. The script writes to `release`. The release job runs in `release`, so its values win from then on. The old two in the repository stay and do no harm; they can be deleted once a build was signed with the new ones. The first check afterwards is `gh secret list --env release`: two names, both dates new.
- **Part B: open, probably not needed.** The check of the notary login ended with 69, "No Keychain password item found", while this Mac's screen was locked; saved logins can be unreadable then. The same login worked in phase 27. Check again with the screen unlocked before asking the owner for anything. Only local notarizing needs it; the release run on GitHub has its own.
- **Keychain Access asks for the Mac's password before it opens** on macOS 27.3, and closes on Cancel. The plan expected the first password window only at the export. So its clicks could not be rehearsed in the guest; see "What the owner is the first to see".
- This Mac has macOS 27.3.1 by now, the guest 27.3.

## The owner's steps, ready to hand over

Before: this branch has to be joined, so that the script is in the project folder. Labels in *italics* were read in the files of the app, not seen on the screen.

> About 20 minutes, all at this Mac. Nothing here changes the Portty you have installed. The old certificate stays where it is: please don't delete or revoke it.
>
> **A. The new certificate for GitHub (10 minutes)**
>
> 1. In a terminal, run:
>
>        open -a "Keychain Access"
>
>    If a window says "Manage Your Passwords in the New Passwords App", click **Open Keychain Access** (the lower button, not the blue one).
> 2. macOS says "Keychain Access is trying to access information saved in your keychains" and asks for your Mac's login password. Enter it and click **OK**.
> 3. Choose *login* on the left, then *My Certificates* at the top. Find the two rows "Developer ID Application: …" and click the one with **January 2028** under *Expires*. Only that row may be selected. If you don't see the date, make the window wider.
> 4. In the menu bar choose File, *Export Items…*. *File Format*: *Personal Information Exchange (.p12)*. Name: `portty-signing`. Folder: Downloads, not Desktop or Documents, because iCloud Drive may copy those. Save.
> 5. macOS asks for a password "which will be used to protect the exported items". Make one up, only plain letters and digits, and enter it twice. You need it once more in step 7.
> 6. macOS says that Keychain Access *wants to export key …* and asks for the *login* keychain password. That is your Mac's login password again. Enter it and allow it, just this once.
> 7. In a terminal, in the Portty project folder, run:
>
>        bash scripts/replace-signing-secrets.sh ~/Downloads/portty-signing.p12
>
>    It asks for the password from step 5 and shows nothing while you type. If macOS asks whether the terminal may use your Downloads folder, allow it. It should end with these two lines:
>
>        This is the certificate Portty's profile names, valid until Jan … 2028.
>        Done. Both secrets are replaced and the file is deleted.
>
>    If it says anything else, stop there and send me that line. It never shows anything secret.
>
> **B. The notary login (only if the check fails with the screen unlocked)**
>
> 8. The same command as last time, with your Apple Account's address:
>
>        xcrun notarytool store-credentials portty-notarize --apple-id YOUR_APPLE_ID --team-id S2K7P43927
>
>    It asks for the app-specific password. Type it there only, never in this chat. If you don't have it any more, make a new one at account.apple.com, under Sign-In and Security, App-Specific Passwords.
>
> **C. The test Mac (5 minutes)**
>
> 9. Tell me "I'm here for part C". I start the test Mac. That takes about three minutes; then a window named portty-v210 shows its screen, with System Settings in front. It asks for its own password three times, the same one as last time. That is the test Mac's password, not your Mac's.
>
> *Screen Recording*
>
> 10. The page is "Screen & System Audio Recording". The upper list says "No Items". Click the small **+** under it.
> 11. A window says "Privacy & Security is trying to modify your system settings." Type the password, click **Modify Settings**.
> 12. *A window to choose an app opens. Choose Applications, then Portty, and click Open.* Portty should now be in the upper list, switched on. If it is off, switch it on. *If macOS wants to quit and reopen Portty, that is fine.*
>
> *Accessibility* (I open the page: "System & App Protection Override")
>
> 13. Click the small **+**, then **Portty** under "Recently Requested".
> 14. "Choose Apps for “Portty” to Control": click **Override System Protections** on the left, not the blue button.
> 15. A list of five red warnings. Click **OK** at each one; scroll down for the last three. Each OK turns into "Undo". This gives Portty full control of the test Mac, and only of that one.
> 16. Click **Allow System & App Protection Override** at the bottom left. A window asks "Allow “Portty” to override system protections so it can control your Mac and apps?" Type the password, click **Modify Settings**. Portty should now be in the list.
>
> *One setting that every normal Mac has* (I open the page: "Privacy & Security")
>
> 17. Scroll to the end. At "Allow applications from" click **Anywhere** and choose **App Store & Known Developers**. The window of step 11 comes again: password, **Modify Settings**.
>
> That's all. I check the rest and shut the test Mac down.

### What the owner is the first to see

- Steps 3 to 6, all of them: agents don't type into a password window, and Keychain Access doesn't open without one. The words come from the app's and macOS's own files, the order from the plan. The button in step 6 is unknown (OK, or Allow beside Always Allow), and so is whether Touch ID is offered. If a word differs, ask for it instead of guessing.
- The real certificate in the script, and the real `gh`. Its login on this Mac can list the secrets of `release`; that it may write them shows only in step 7. If it may not, the script says so, keeps the file, and the same command can be run again.
- Part B. Nothing of it was tried.
- Everything after the three password windows of part C: step 12 as a whole, whether Portty stands in both lists afterwards, and whether macOS asks for more in step 17. In phase 27 no question to quit and reopen came. Clicked and seen: steps 10, 11, 13 to 17 up to each password window, which was then cancelled.
- How the test Mac's window looks on this Mac: not seen. That it was there, 1024 x 796 points and on the screen, came from the list of windows.

A step of part A that goes wrong before step 7 has changed nothing. After step 7 the old state comes back only by exporting the old certificate; the script refuses that one on purpose while the profile names the new one.

## Part C, for the main session

`portty-v210` has the published v2.1.0, downloaded with Safari and installed from its DMG. Both permissions are off. It is shut down and the image is detached. Details: evidence/vm-baseline.log.

Three passwords, not two: macOS asks once for each permission, and once for "Allow applications from". The image comes with **Anywhere**, which means Gatekeeper is off: `spctl` accepts everything there, so the updater's own check would prove nothing in 32-03 and later. Phase 27's guest had "App Store & Known Developers". Step 17 sets it; without it, say so in every update result.

**Start, only after "I'm here for part C":**

    hdiutil attach "/Volumes/Extreme Pro/PorttyVMs.sparsebundle" -nobrowse
    bash spike/icloud/build/vm/p32/visit.sh portty-v210

It opens the guest in a window of its own (`tart run` without `--no-graphics`), waits for the login, opens the page of step 10 and ends with "ready" and the name of the app in front, which must be "System Settings". The rehearsal took 2 min 47 s. Afterwards the script was changed (it no longer opens Portty first, and waits longer), so in this form it wasn't run as a whole; each command in it was. An "App Background Activity" notice may cover the top right of the page. It hides none of the buttons.

**Open the other two pages** with `bash spike/icloud/build/vm/p32/vm.sh portty-v210 'open "URL"'`:

- step 13: `x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility`
- step 17: `x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?Security`

Portty's own window stays closed until step 17 is done: it takes up to a minute to come and could take the keyboard while the owner types a password.

**Check after steps 12 and 16**, before going on: `vm.sh portty-v210 'curl -s --unix-socket "Library/Application Support/portty/daemon.sock" http://x/desktop/permissions'` must say `"sr":true`, then `"ax":true`. After step 17 `spctl --status --verbose` must say "assessments enabled" and "developer id enabled".

**If something goes wrong:** Cancel in a password window changes nothing; in step 16 the list with the five confirmations stays open, so only **Allow** has to be clicked again. If "Portty" isn't under **+** in step 13, **Choose App…** above it should lead to the same place (not tried).

**After the owner has gone**, without a password: shut down with `off.sh`, start with `on.sh`, open Portty from Finder, choose Portty, Settings…, Sharing, and the button at Permissions (now **Set Up Permissions…**, afterwards **Review Permissions…**). Both rows must say "Granted". Click **Test Capture**; macOS asks once whether Portty may bypass the private window picker: **Allow**, as in phase 27. Then `off.sh` and detach the image.

### What is in the guest that a user's Mac doesn't have

- One line in `~/.ssh/authorized_keys`. Its private half is `spike/icloud/build/vm/p32/key`, not in git. Clones take it along, so the later plans can use `vm.sh CLONE`. The same line is in the shell's history.
- From the image itself: remote login, sudo without a password, full disk access for ssh, Gatekeeper off (until step 17).
- From the installation, as at a user's: the DMG in the Trash, and Portty's access to the Downloads folder. **So macOS shouldn't ask for Downloads again in 32-03's update-dmg**, contrary to what M-170 expects.
- macOS asked about notifications from Portty at 14:21 (guest time). Not answered; the question may come back in an update test and isn't caused by the update.

### Traps

- Never turn Gatekeeper on with `spctl --global-enable`: it lands on "App Store" only, which blocks Portty, and both ways back need the password. The first clone of this run was thrown away for that.
- The VNC picture comes only while something changes. `defaults write com.apple.menuextra.clock ShowSeconds -bool true; killall ControlCenter` in the guest helps; delete the key again before the shutdown.
- `see.py` can show the picture from before a click; take a second one before clicking again. Keys typed too early go to Finder.
- No `screencapture` on this Mac: macOS then asks the user for Screen Recording.
- After a restart macOS opens the apps of the last session again. Close System Settings before `off.sh`.

### Seen in v2.1.0, not part of this plan

- Its permission sheet tells the user to "turn on Portty", but on macOS 27.3 both lists are empty and Portty has to be added with **+**. Phase 27 saw the same.
- After **Quit GUI Only** a double-click on Portty in Finder didn't bring the window back within 20 seconds. Tried once. The icon in the menu bar wasn't tried in that state.
