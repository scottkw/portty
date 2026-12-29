# Phase 29, found out of scope

- 29-02, VM, seen once after a guest restart: the app was reopened at login (06:24:40 guest UTC) while the background service was still not running 36 s later (launchctl: runs = 0); it was running about 80 s after the app. No 29-02 change touches the service's start. Not investigated.

## Seen in 29-06, not from this phase

- **A full-screen program keeps its size until someone types.** Opening a tab, or a banner that comes or goes, doesn't change the size a program has (the rule of v1.0, INPT-06: only typing, a window resize or a zoom takes the size). The app scales the picture to fit; if the program is smaller than the window, the rest stays empty. Seen with `vim`: started from `portty attach` at 80x24 it shows 24 rows in the app, and after a banner has left two rows stay empty, both until the next key. Not a defect of this phase; worth a thought if it annoys.
