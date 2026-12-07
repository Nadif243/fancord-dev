Furniture pictures go in this folder, named from the item's ID in ../catalog.json:

  - Directional pair (recommended): <id>_left.png and <id>_right.png
      e.g. furniture_low_table_left.png (default, facing front-left along W x D)
           furniture_low_table_right.png (facing front-right along D x W)
  - Symmetric item (single file): <id>.png
      e.g. furniture_food_bowl.png (mirrored automatically if rotated right)

Do not put both <id>.png and <id>_left.png/_right.png for the same item, and do not provide only <id>_right.png without <id>_left.png.
Embed previews (/shop, /gacha, /room) always show the _left (or plain) sprite.

The picture's width must match the item's footprint:
  32 px for 1x1, 48 px for 2x1, 64 px for 2x2.
Its bottom edge sits on the bottom of the footprint.
Use only colors from ../palette.txt with fully opaque or fully transparent pixels.
(This note is here because Go cannot embed an empty folder.)
