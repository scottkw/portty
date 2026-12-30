# 32-01: notes, before the plan is finished

Task 1 is done, of Task 2 the steps 1, 2, 4 and 5. **Left: Task 2 step 3 (needs the owner's OK for a download in the guest) and Task 3 (the owner's visit).** No summary; STATE.md, ROADMAP.md and REQUIREMENTS.md untouched. SIGN-03 and REL-03 stay open until 32-12.

`plan_head_before: 5e21bc36fb7e423c64d3d19645fd70371bf18995` (also in `.git/worktrees/wt-3201/gsd-plan-head-before-32-01`, which goes when the worktree goes).

Commits: `4f55faf4` (failing tests), `37f8c9d4` (the script, build.yml, TESTING.md), `53f392b6` (wording), and the one with this file.

## What there is

- `scripts/replace-signing-secrets.sh FILE`: asks for the file's password, checks the file against `build/Portty.provisionprofile`, sends the password and then the file to the environment `release`, deletes the file. Works from any folder.
- `tests/replace-signing-secrets.test.sh`: 20 checks, run by build.yml.
- TESTING.md: the test in Section 2 (build-script 4, total 523), Category BV with M-288. **For whoever joins the branches:** both sides may have changed the total; count again. There is no row in Section 4 for the new test yet, because this run was told to leave the rest of TESTING.md alone; add one for REL-03.
- In `spike/icloud/build/vm/p32/` (not in git): `on.sh GUEST`, `off.sh GUEST`, `vm.sh GUEST COMMAND`, `see.py`.

## What was found

- **The two signing secrets are in the repository, not in the environment `release`**, which exists and is empty. The script writes to `release`. The release job runs in `release`, so its values win from then on. The old two in the repository stay and do no harm; they can be deleted once a build was signed with the new ones. The first check afterwards is `gh secret list --env release`: two names, both dates new.
- **Part B is needed**: the check of the notary login ended with 69. The usual cause is that the login isn't saved on this Mac any more. If `store-credentials` succeeds and the check still fails, it is something else, for example an agreement at Apple that waits for a yes. Only local notarizing needs this login; the release run on GitHub has its own.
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
> **B. The notary login (needed)**
>
> 8. The same command as last time, with your Apple Account's address:
>
>        xcrun notarytool store-credentials portty-notarize --apple-id YOUR_APPLE_ID --team-id S2K7P43927
>
>    It asks for the app-specific password. Type it there only, never in this chat. If you don't have it any more, make a new one at account.apple.com, under Sign-In and Security, App-Specific Passwords.
>
> **C. Two permissions in the test Mac (5 minutes)**: as in the plan, once step 3 of Task 2 has run. Its clicks are not rehearsed yet.

### What the owner is the first to see

- Steps 3 to 6, all of them: agents don't type into a password window, and Keychain Access doesn't open without one. The words come from the app's and macOS's own files, the order from the plan. The button in step 6 is unknown (OK, or Allow beside Always Allow), and so is whether Touch ID is offered. If a word differs, ask for it instead of guessing.
- The real certificate in the script, and the real `gh`. Its login on this Mac can list the secrets of `release`; that it may write them shows only in step 7. If it may not, the script says so, keeps the file, and the same command can be run again.
- Part B. Nothing of it was tried.

A step that goes wrong before step 7 has changed nothing. After step 7 the old state comes back only by exporting the old certificate; the script refuses that one on purpose while the profile names the new one.

## For Task 2 step 3

- `tart clone portty-base portty-v210` again, it takes a second. The clone of this run is deleted: it had throwaway certificates and a login key in it.
- Attach `PorttyVMs.sparsebundle` first and detach it at the end. It is detached now.
- Way in without a password: `ssh-keygen` a new key into the folder that `vm.sh` names, open Terminal from the Dock and type the public half into `~/.ssh/authorized_keys` with `see.py NAME text "…"`. `rfb.py`'s own `type` loses Shift: `~`, `|`, `_` and capitals come out wrong.
- The guest's screen gives a picture only while something on it changes. `see.py --blink` types spaces meanwhile and takes them back; at a shell prompt only.
- Spotlight finds nothing in this image. `strings` and other developer tools make macOS offer a download: don't call them there.
