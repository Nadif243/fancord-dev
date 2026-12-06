// Package assets holds the game's pictures and lists inside the bot program itself.
//
// "Embedded" means these files are copied into the compiled bot when it is built, so there is nothing to mount or forget:
// the program and its pictures always belong together. (go:embed can only reach files at or below its own folder,
// which is why this tiny package sits at the top of the repo, next to the folders it embeds.)
package assets

import "embed"

// FS has the palette (palette.txt), the item list (catalog.json), the numbers of the game (tuning.json) and one folder per kind of picture.
// The file name of a picture, without ".png", is the item's ID.
//
//go:embed palette.txt catalog.json tuning.json galih floor_styles wall_styles furniture wall_decor foods tokens
var FS embed.FS
