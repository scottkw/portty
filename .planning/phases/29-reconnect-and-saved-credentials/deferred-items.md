# Phase 29, found out of scope

- 29-02, VM, seen once after a guest restart: the app was reopened at login (06:24:40 guest UTC) while the background service was still not running 36 s later (launchctl: runs = 0); it was running about 80 s after the app. No 29-02 change touches the service's start. Not investigated.
