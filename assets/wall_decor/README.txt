Wall decor pictures go in this folder, named from the item's ID in ../catalog.json:

  - Directional pair: <id>_left.png (for the left wall) and <id>_right.png (for the right wall)
      e.g. decor_poster_galih_left.png and decor_poster_galih_right.png
  - Single left-wall file: <id>.png (or <id>_left.png alone)
      When hung on the right wall, the bot automatically flips it and darkens it to match the right wall.
      When <id>_right.png exists, the bot uses it as drawn (so letters and custom lighting stay intact).

Do not put both <id>.png and <id>_left.png/_right.png for the same item, and do not provide only <id>_right.png without <id>_left.png.
Embed previews (/shop, /gacha, /room) always show the _left (or plain) sprite.

A decor item covers cells of a wall: "footprint": { "w": columns, "d": rows } in the catalog. A wall has 4 columns and 2 rows.
Column 1 is next to the back corner, row 1 is at the top. Every cell is 16 px wide and 36 px tall.
Size, for w columns and d rows:   width = 16 * w     height = 36 * d + 8 * w - 1
    1x1: 16 x 43      2x1: 32 x 51      1x2: 16 x 79      2x2: 32 x 87

Inside that box, the picture may only use the slanted band of its wall (column x counted from 0):
  Left wall  (_left.png or plain): top = (8 * w - 1) - x / 2,   bottom = top + 36 * d - 1
  Right wall (_right.png):         top = x / 2,                  bottom = top + 36 * d - 1
Everything outside the band stays transparent. Run `go run ./cmd/galihcheck` to check your work.
(This note is also here because Go cannot embed an empty folder.)
