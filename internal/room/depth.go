package room

// drawOrder says in which order to draw the footprints so that nearer things cover farther things. It returns indexes into fps.
//
// Sorting by "how far to the front" alone breaks as soon as something is bigger than one tile: a 2x2 table and a 1x1 lamp beside it
// can have the same distance and still need a definite order. So the rule is about what each pair really does:
//
//	A must be drawn before B when A lies completely at smaller x than B and they share some y rows,
//	or A lies completely at smaller y than B and they share some x columns.
//
// Pairs that follow neither rule never cover each other on screen, so their order does not matter and the front-tile sum decides.
// This is a topological sort: always take an item that nothing else still has to come before.
func drawOrder(fps []Footprint) []int {
	n := len(fps)
	before := make([][]int, n) // before[a] = the items that must come after a
	waiting := make([]int, n)  // how many items still have to be drawn before this one
	for a := 0; a < n; a++ {
		for b := 0; b < n; b++ {
			if a != b && mustPrecede(fps[a], fps[b]) {
				before[a] = append(before[a], b)
				waiting[b]++
			}
		}
	}

	done := make([]bool, n)
	order := make([]int, 0, n)
	for len(order) < n {
		pick := -1
		for i := 0; i < n; i++ { // best among the ready items
			if done[i] || waiting[i] > 0 {
				continue
			}
			if pick < 0 || firstBefore(fps, pick, i) {
				pick = i
			}
		}
		if pick < 0 {
			// A cycle: the rules contradict each other (it takes odd, pinwheel-shaped layouts). Fall back to plain front-to-back order for what is left.
			for i := 0; i < n; i++ {
				if !done[i] && (pick < 0 || firstBefore(fps, pick, i)) {
					pick = i
				}
			}
		}
		done[pick] = true
		order = append(order, pick)
		for _, b := range before[pick] {
			waiting[b]--
		}
	}
	return order
}

// firstBefore says whether item i should be drawn before item pick, when both are ready: it is farther back (smaller front-tile sum).
// On a tie the smaller x goes first, and a full tie keeps the earlier item of the list first, so the result never depends on luck.
func firstBefore(fps []Footprint, pick, i int) bool {
	a, b := fps[pick], fps[i]
	if a.frontSum() != b.frontSum() {
		return b.frontSum() < a.frontSum()
	}
	return b.X < a.X
}

// mustPrecede is the rule in the comment of drawOrder.
func mustPrecede(a, b Footprint) bool {
	overlapY := a.Y < b.Y+b.D && b.Y < a.Y+a.D
	overlapX := a.X < b.X+b.W && b.X < a.X+a.W
	return (a.X+a.W <= b.X && overlapY) || (a.Y+a.D <= b.Y && overlapX)
}
