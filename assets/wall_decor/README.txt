Wall decor pictures go in this folder, one PNG per item, named exactly like the item's ID in ../catalog.json
(for example decor_poster_galih.png).

A decor item covers cells of a wall: "footprint": { "w": columns, "d": rows } in the catalog. A wall has 4 columns and 2 rows.
Column 1 is next to the back corner, row 1 is at the top. Every cell is 16 px wide and 36 px tall.
Draw the picture for the LEFT wall; the bot flips it and makes it darker for the right wall (so keep letters out of it).

The picture is slanted like the wall: its top and bottom edges both go up one pixel every two columns toward the right.
Size, for w columns and d rows:   width = 16 * w     height = 36 * d + 8 * w - 1
    1x1: 16 x 43      2x1: 32 x 51      1x2: 16 x 79      2x2: 32 x 87
Inside that box, the picture may only use the sloped band: in column x (counted from 0) the rows from
(8 * w - 1) - x / 2   down to   that + 36 * d - 1     (x / 2 rounded down). Everything else stays empty.
The check (go run ./cmd/galihcheck) tells you the first pixel that breaks this.

(This note is also here because Go cannot embed an empty folder.)
