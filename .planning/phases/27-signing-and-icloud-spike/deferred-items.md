# Phase 27: found, not fixed

- **macOS 27.3 moved the Accessibility grant** (27-05 Task 2, VM, v2.1.0; not caused by the update). Portty's "Open System Settings" button for Accessibility opens "System & App Protection Override", where adding Portty means six warnings and a password. The Set Up Desktop Sharing sheet still calls the place "Device Control and Data Access" (`frontend/src/components/DesktopSetupSheet.tsx`). Checked: the override makes `ax` true. Not checked: whether a grant made on macOS 27.2 carries over to 27.3.
