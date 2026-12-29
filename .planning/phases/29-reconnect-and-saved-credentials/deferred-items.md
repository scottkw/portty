# Phase 29, found out of scope

- 29-02, VM, seen once after a guest restart: the app was reopened at login (06:24:40 guest UTC) while the background service was still not running 36 s later (launchctl: runs = 0); it was running about 80 s after the app. No 29-02 change touches the service's start. Not investigated.

## Seen in 29-06, not from this phase

- **A full-screen program started by a small viewer shows short in a bigger one.** `vim` started from `portty attach` at 80x24, then the same tab opened for the first time in the app: the app shows lines 13 to 36 and an empty rest until the next key or click redraws it. `vim` itself knows the new size (35 rows). The same without any banner. Seen on 2.9.5 with an SSH tab; a local shell was not tried.
