Wall decor pictures go in this folder, named from the item's ID in ../catalog.json:

  - Directional pair (named by the direction the art FACES, matching furniture/):
      <id>_left.png   — faces front-left (hangs on the RIGHT wall; also used for embed previews)
      <id>_right.png  — faces front-right (hangs on the LEFT wall)
      e.g. decor_poster_galih_left.png and decor_poster_galih_right.png
      Both files are drawn as-is (no auto-flip or auto-darkening).
  - Single file (legacy/symmetric): <id>.png
      Drawn for the LEFT wall (faces front-right); automatically flipped and darkened for the right wall.

Do not put both <id>.png and <id>_left.png/_right.png for the same item, and do not provide only <id>_right.png without <id>_left.png.

A decor item covers cells of a wall: "footprint": { "w": columns, "d": rows } in the catalog. A wall has 4 columns and 2 rows.
Column 1 is next to the back corner, row 1 is at the top. Every cell is 16 px wide and 36 px tall.
Size, for w columns and d rows:   width = 16 * w     height = 36 * d + 8 * w - 1
    1x1: 16 x 43      2x1: 32 x 51      1x2: 16 x 79      2x2: 32 x 87

Inside that box, the picture may only use the slanted band of its wall (column x counted from 0):
  Left wall  (_right.png or plain): top = (8 * w - 1) - x / 2,  bottom = top + 36 * d - 1
  Right wall (_left.png):           top = x / 2,                 bottom = top + 36 * d - 1
Everything outside the band stays transparent. Run `go run ./cmd/galihcheck` to check your work.
(This note is also here because Go cannot embed an empty folder.)
