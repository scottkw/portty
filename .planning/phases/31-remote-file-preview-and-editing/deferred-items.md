# Deferred items, phase 31

- [31-05] `TestHandoff_HappyPath` (internal/daemon/handoff_test.go) fails about once in 1024 runs with "a wrong token got 302". It writes `xx` over the last two characters of the token, and the last base64 character has two bits that the decoder ignores: a signature that ends in `xw` stays the same one. Seen once on 2026-12-30. Fix: change a character in the middle of the signature. **Fixed on 2026-12-30.**
