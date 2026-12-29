# Phase 30: Deferred items

Found while working on this phase, not caused by it, not fixed here.

- `tests/check-share-removal.sh` failed on the Local Network help line of `b45d70dd` (found in 30-01). **Fixed** before the next push: the line now says "on the same local network"; the gate is unchanged.
- **Servers that refuse to set permissions** (found in 30-04, by design): every upload to one fails, with the server's own words, so that a private file is never readable without a word. Some SFTP gateways in front of cloud storage are said to refuse this; not checked. If the owner meets one, decide whether to ask and upload anyway.
