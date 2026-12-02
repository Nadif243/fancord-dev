// Package assets holds the game's pictures inside the bot program itself.
//
// "Embedded" means the .png files are copied into the compiled bot when it is built, so there is nothing to mount or forget:
// the program and its pictures always belong together. (go:embed can only reach files at or below its own folder,
// which is why this tiny package sits at the top of the repo, next to the folders it embeds.)
package assets

import "embed"

// FS has one folder per kind of picture. The file name without ".png" is the picture's ID.
//
//go:embed galih floor_styles wall_styles
var FS embed.FS
