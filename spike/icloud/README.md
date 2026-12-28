# Portty Probe: iCloud sync test (Phase 27)

Status: signed and notarized; install, launch and commands rehearsed in a VM without iCloud. Sync between two Macs is not tested yet.

This is throwaway code that answers SIGN-01: whether a Developer ID build can sync between two Macs by iCloud key-value storage, by synced Keychain items, or both. One Go and Objective-C binary is an app with a window, a launchd daemon and a command through a symlink, which is Portty's shape.

## Never part of the app

`spike/icloud` is a nested Go module (its own `go.mod`, no dependencies). The app never imports or builds it: the root `go list ./...` lists no spike package, and the root `go test ./...` does not run its tests. Nothing in `build/`, `build.sh` or the release workflow refers to it.

Everything it owns is its own, so it never touches an installed Portty:

| | |
|---|---|
| App ID | `app.portty.iCloudProbe` |
| launchd job | `app.portty.iCloudProbe.daemon` |
| Folder | `~/Library/Application Support/PorttyProbe` |
| Command | `portty-probe` |
| Keychain access group and key-value store | `S2K7P43927.app.portty.iCloudProbe` |

## Layout

| Path | What it is |
|------|------------|
| `verdict.go` | the synced value, the echo rule and what counts as sync |
| `main.go` | the roles, the 30 second tick, the log, `install`, `status`, `uninstall` |
| `bridge_darwin.go`, `probe_darwin.m` | cgo bridge: key-value store, Keychain, entitlement read-back, window |
| `main_test.go` | verdict rules and the commands with fake Apple calls |
| `build.sh`, `Info.plist`, `entitlements.plist` | signing, the launch gate and notarizing |
| `portty-real.entitlements.plist` | the same keys for Portty's real App ID, for the VM build only |

## Rebuild

```sh
GOTOOLCHAIN=go1.26.11 go -C spike/icloud test ./...
PROBE_PROFILE=<profile file> bash spike/icloud/build.sh              # signed build/Portty Probe.app
PROBE_PROFILE=<profile file> bash spike/icloud/build.sh --notarize   # and build/PorttyProbe.zip
```

`*.provisionprofile` here is ignored by git.

## What is stored, and where

Each Mac is labelled `home` or `office` by `install`. The app and the daemon each own one slot per route, named `home.app`, `home.daemon`, `office.app` and `office.daemon`, and write only their own. The value is `label|mode|random nonce|unix time|echo`, where the echo is the last nonce read from the other Mac's slot of the same mode. A new nonce is written every 10 minutes. No host name, account name or secret is written.

| Where | What |
|---|---|
| iCloud key-value storage | the four slots (route `kv`) |
| Synced Keychain items, service `app.portty.iCloudProbe` | the four slots (route `kc`) |
| `~/Library/Application Support/PorttyProbe/` | `label`, `app.jsonl`, `daemon.jsonl` (one line per tick), the `portty-probe` symlink |
| `~/Library/LaunchAgents/app.portty.iCloudProbe.daemon.plist` | the daemon's job |

A build without the entitlements writes nothing to iCloud or the Keychain.

## Verdict words

`status [minutes]` judges the last 30 minutes (or the minutes given) from this Mac's own log, one line per route and mode.

| Word | Meaning |
|---|---|
| `pass` | the other Mac sent back a nonce this Mac wrote inside the window: both directions work. The only pass |
| `one-way` | a new value of the other Mac arrived, but without a fresh echo of this Mac: only other Mac to this Mac is shown |
| `stale` | only an old value of the other Mac, or an echo of an old or unknown nonce |
| `same-mac` | only a value carrying this Mac's own label was read; never sync |
| `not-arrived` | nothing of the other Mac, and no error, for the minutes shown |
| `not-entitled` | the signature lacks the entitlement, or the Keychain answered -34018 |
| `locked` | the Keychain answered -25308 |
| `error` | any other Keychain status, or the key-value synchronize returned false |
| `no record` | that process logged nothing under this label |

A process that is killed at launch (exit 137, `Killed: 9`, no output) means macOS refused the signature, not that sync failed.

## Office Mac steps

On the office Mac's own desktop (in front of it, or seen through Portty's Desktop tab), in the Terminal app there and never in a Portty terminal tab: a Portty tab runs under Portty's own background service and would mix the two apps in the test.

Open the app:

```
Open Portty Probe from Applications.
```

If macOS says it was downloaded from the internet, click Open. The window says to run the install command first.

Install:

```
"/Applications/Portty Probe.app/Contents/MacOS/portty-probe" install office
```

Status:

```
"$HOME/Library/Application Support/PorttyProbe/portty-probe" status
```

Remove, only when asked to (it also removes this Mac's synced values). Afterwards close the Portty Probe window, which quits the app, and drag Portty Probe from Applications to the Trash (Finder refuses while the app is open):

```
"$HOME/Library/Application Support/PorttyProbe/portty-probe" uninstall
```
