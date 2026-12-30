# Phase 32: found on the way, not part of a plan yet

- **The permission sheet says "turn on Portty"**, but on macOS 27.3 both lists are empty and Portty has to be added with **+** (seen in v2.1.0 in the guest, phase 27 and 32-01). Decide before the first v3.0 test build.
- **After Quit GUI Only a double-click on Portty in Finder didn't bring the window back within 20 seconds** (v2.1.0 in the guest, tried once). 31-10 checks it with `check=reopen-after-quit-gui`.
