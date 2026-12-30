# Phases 27 to 30 together: early integration check

Judged at commit 20ad08ad by reading only, on 2026-12-29. No blocker. Five faults between the phases, and a sixth found by GitHub's run on ff4532b6. All six were real and are fixed; see Outcome.

| # | Fault | Where | Smallest fix | When |
|---|---|---|---|---|
| 1 | A shared SSH tab follows an edited connection to another server: a viewer with write access presses Reconnect and gets a shell on a server that was never shared | internal/sshconn/link.go `restart`, internal/daemon/ssh.go `setLink`, internal/relay/link.go `RequestReconnect` | Stop sharing before ssh starts when the server isn't the one shared. Compare user@host:port as ssh evaluates it, not only `Server` (user@host) | Before the release. **Owner, 2026-12-29: "Yes, stop sharing"**, also when the owner's other Mac views through that share; the owner can share again. The same server: as now |
| 2 | After Reload on the page's error screen, SFTP tabs and transfers run on, unseen | app.go `domReady`, frontend/src/main.tsx, App.tsx `init` | `CloseAll` at the start of `domReady`; first make sure that Wails calls it on each load | Before phase 31 |
| 3 | An open SFTP tab hides the banner after a failed service start, and the sessions aren't reopened when the service is back | frontend/src/App.tsx, the two conditions on `tabs.length` | `tabs.every(isSFTP)` in both | Before phase 31 |
| 4 | An old save question replaces a newer saved sign-in and still says "Save" | internal/sshconn/signin.go `save` | Refuse as expired when the item now there isn't the one this attempt loaded; the same secret and binding counts as saved | Before phase 32 |
| 5 | Delete Connection removes the saved sign-in although deleting the connection then fails | app_ssh.go `DeleteConnection` | Check the catalog's status first; after a successful delete remove saved items once more | Before phase 32 |
| 6 | A session's end waits for a link report that is still under way: the tab stays "running" for 20 s and more when the service goes away at that moment | internal/daemon/client.go `resendLink`, the lock of `ReportLink` | Waiting for the lock ends with the context | Before the release |

## Outcome

| # | What was done | Tests |
|---|---|---|
| 1 | The supervisor tells the service user@host:port as ssh evaluates them, in the report that is confirmed right before ssh starts and in the one after the sign-in. The service ends the share when they changed, or when an older build can't say which server it was or is. The Share popover says why. The identity moves with the session in an update | `TestSSHLink_ShareEndsAtAnotherServer`, `TestSSHLink_ShareByReports`, `TestSSHSession_HandoffKeepsLockAndServer`, SharePopover.test.tsx, App.connections.test.tsx |
| 2 | Wails sends `DomReady` from WebKit's `didFinishNavigation`: once for each finished load of the page, a reload too, and for nothing else. `domReady` ends all SFTP tabs without holding the message loop | `TestDomReady_ReloadEndsSFTPTabs` |
| 3 | Both conditions are `every(isSFTP)`. The notice also moved above the tab area: an SFTP tab's panel covers all of it, so the condition alone would have changed nothing on screen | App.sftp.test.tsx |
| 4 | Save refuses as expired when the item there now is neither the one this tab found nor the one it would save. Nothing there any more: it saves | `TestSaveQuestion_NewerSaved` |
| 5 | The secrets still go before the record, but only once the new file is written beside the old one: a check of the status alone would have missed a disk or folder that can't be written. They are removed once more after the delete | `TestDeleteConnection_AllKinds` |
| 6 | The lock is a channel, and waiting for it ends with the context. So does the wait between two tries at a service that is handing over (up to 2 s) | `TestSaveQuestion_EndsBehindAReport`, `_EndsInAFreeze` |

Not settled by reading: a reload in the built app (Wails' source says that `DomReady` fires again); an old v2.1.0 Mac that views a lost SSH tab; SSH and SFTP saving at the same moment.
