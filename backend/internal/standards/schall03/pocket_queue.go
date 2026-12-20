package schall03

// pocketBefore orders the queue: by distance, then by state, so that equal
// distances come out in the same order on every run.
func pocketBefore(a, b pocketItem) bool {
	return a.distM < b.distM || a.distM == b.distM && a.state < b.state
}

func pushItem(h []pocketItem, it pocketItem) []pocketItem {
	h = append(h, it)

	for i := len(h) - 1; i > 0; {
		parent := (i - 1) / 2
		if !pocketBefore(h[i], h[parent]) {
			break
		}

		h[i], h[parent] = h[parent], h[i]
		i = parent
	}

	return h
}

func popItem(h []pocketItem) ([]pocketItem, pocketItem) {
	top := h[0]
	last := len(h) - 1
	h[0] = h[last]
	h = h[:last]

	for i := 0; ; {
		least, l, r := i, 2*i+1, 2*i+2
		if l < len(h) && pocketBefore(h[l], h[least]) {
			least = l
		}

		if r < len(h) && pocketBefore(h[r], h[least]) {
			least = r
		}

		if least == i {
			break
		}

		h[i], h[least] = h[least], h[i]
		i = least
	}

	return h, top
}
