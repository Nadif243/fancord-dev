Token pictures go in this folder, one PNG per item, named exactly like the item's ID in ../catalog.json
(for example token_pull.png).

A token icon may be up to 32x32 pixels (32x32 is the standard canvas size), with fully opaque or fully transparent pixels only,
using only colors from ../palette.txt. Run `go run ./cmd/galihcheck` to check your work.
(This note is here because Go cannot embed an empty folder.)
