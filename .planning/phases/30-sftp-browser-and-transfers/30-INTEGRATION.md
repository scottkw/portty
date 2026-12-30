# Phases 27 to 30 together: early integration check

Judged at commit 20ad08ad by reading only, on 2026-12-29. No blocker. Five faults between the phases, all open.

| # | Fault | Where | Smallest fix | When |
|---|---|---|---|---|
| 1 | A shared SSH tab follows an edited connection to another server: a viewer with write access presses Reconnect and gets a shell on a server that was never shared | internal/sshconn/link.go `restart`, internal/daemon/ssh.go `setLink`, internal/relay/link.go `RequestReconnect` | Stop sharing before ssh starts when the server isn't the one shared. Compare user@host:port as ssh evaluates it, not only `Server` (user@host) | Before the release. **Owner, 2026-12-29: "Yes, stop sharing"**, also when the owner's other Mac views through that share; the owner can share again. The same server: as now |
| 2 | After Reload on the page's error screen, SFTP tabs and transfers run on, unseen | app.go `domReady`, frontend/src/main.tsx, App.tsx `init` | `CloseAll` at the start of `domReady`; first make sure that Wails calls it on each load | Before phase 31 |
| 3 | An open SFTP tab hides the banner after a failed service start, and the sessions aren't reopened when the service is back | frontend/src/App.tsx, the two conditions on `tabs.length` | `tabs.every(isSFTP)` in both | Before phase 31 |
| 4 | An old save question replaces a newer saved sign-in and still says "Save" | internal/sshconn/signin.go `save` | Refuse as expired when the item now there isn't the one this attempt loaded; the same secret and binding counts as saved | Before phase 32 |
| 5 | Delete Connection removes the saved sign-in although deleting the connection then fails | app_ssh.go `DeleteConnection` | Check the catalog's status first; after a successful delete remove saved items once more | Before phase 32 |

Not settled by reading: whether `DomReady` fires again after a reload in the built app; an old v2.1.0 Mac that views a lost SSH tab; SSH and SFTP saving at the same moment.
