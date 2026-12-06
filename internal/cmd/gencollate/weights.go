package main

import "slices"

// weights allocates weights of one level between two limits, as
// CollationWeights does. A weight has 1 to 4 bytes, left-aligned in a
// uint32, and each of its bytes lies between the bounds of its position.
type weights struct {
	middleLength int
	// minBytes and maxBytes hold the bounds of the bytes 1 to 4.
	minBytes, maxBytes [5]uint32
	ranges             []weightRange
}

type weightRange struct {
	start, end    uint32
	length, count int
}

func weightLength(w uint32) int {
	switch {
	case w&0xffffff == 0:
		return 1
	case w&0xffff == 0:
		return 2
	case w&0xff == 0:
		return 3
	}
	return 4
}

func weightTrail(w uint32, length int) uint32 { return w >> (8 * (4 - length)) & 0xff }

func setWeightTrail(w uint32, length int, trail uint32) uint32 {
	shift := 8 * (4 - length)
	return w&(0xffffff00<<shift) | trail<<shift
}

func setWeightByte(w uint32, i int, b uint32) uint32 {
	i *= 8
	mask := uint32(0xffffffff) >> i
	i = 32 - i
	mask |= 0xffffff00 << i
	return w&mask | b<<i
}

func truncateWeight(w uint32, length int) uint32 {
	return w & (0xffffffff << (8 * (4 - length)))
}

func incWeightTrail(w uint32, length int) uint32 { return w + 1<<(8*(4-length)) }

func decWeightTrail(w uint32, length int) uint32 { return w - 1<<(8*(4-length)) }

func newPrimaryWeights(compressible bool) *weights {
	w := &weights{middleLength: 1}
	// After the merge separator 02, up to the trail weight byte FF.
	w.minBytes[1], w.maxBytes[1] = 3, 0xff
	if compressible {
		// Between the compression bytes 03 and FF.
		w.minBytes[2], w.maxBytes[2] = 4, 0xfe
	} else {
		w.minBytes[2], w.maxBytes[2] = 2, 0xff
	}
	w.minBytes[3], w.maxBytes[3] = 2, 0xff
	w.minBytes[4], w.maxBytes[4] = 2, 0xff
	return w
}

func newSecondaryWeights() *weights {
	w := &weights{middleLength: 3}
	// After the level separator 01.
	w.minBytes[3], w.maxBytes[3] = 2, 0xff
	w.minBytes[4], w.maxBytes[4] = 2, 0xff
	return w
}

func newTertiaryWeights() *weights {
	w := &weights{middleLength: 3}
	// Below the case bits.
	w.minBytes[3], w.maxBytes[3] = 2, 0x3f
	w.minBytes[4], w.maxBytes[4] = 2, 0x3f
	return w
}

func (w *weights) countBytes(i int) int { return int(w.maxBytes[i] - w.minBytes[i] + 1) }

func (w *weights) incWeight(weight uint32, length int) uint32 {
	for {
		b := weightTrail(weight, length)
		if b < w.maxBytes[length] {
			return setWeightByte(weight, length, b+1)
		}
		weight = setWeightByte(weight, length, w.minBytes[length])
		length--
	}
}

func (w *weights) incWeightByOffset(weight uint32, length, offset int) uint32 {
	for {
		offset += int(weightTrail(weight, length))
		if uint32(offset) <= w.maxBytes[length] {
			return setWeightByte(weight, length, uint32(offset))
		}
		offset -= int(w.minBytes[length])
		weight = setWeightByte(weight, length,
			w.minBytes[length]+uint32(offset%w.countBytes(length)))
		offset /= w.countBytes(length)
		length--
	}
}

func (w *weights) lengthenRange(r *weightRange) {
	length := r.length + 1
	r.start = setWeightTrail(r.start, length, w.minBytes[length])
	r.end = setWeightTrail(r.end, length, w.maxBytes[length])
	r.count *= w.countBytes(length)
	r.length = length
}

// getWeightRanges sets the ranges of weights between the limits, shortest
// first.
func (w *weights) getWeightRanges(lowerLimit, upperLimit uint32) bool {
	lowerLength := weightLength(lowerLimit)
	upperLength := weightLength(upperLimit)
	if lowerLimit >= upperLimit {
		return false
	}
	// Neither limit may be a prefix of the other.
	if lowerLength < upperLength &&
		lowerLimit == truncateWeight(upperLimit, lowerLength) {
		return false
	}
	// Up to 7 ranges, by their minimum length: lower[4], lower[3], lower[2],
	// middle with 1, upper[2], upper[3] and upper[4]. They may overlap.
	var lower, upper [5]weightRange
	var middle weightRange
	weight := lowerLimit
	for length := lowerLength; length > w.middleLength; length-- {
		if trail := weightTrail(weight, length); trail < w.maxBytes[length] {
			lower[length] = weightRange{
				start:  incWeightTrail(weight, length),
				end:    setWeightTrail(weight, length, w.maxBytes[length]),
				length: length,
				count:  int(w.maxBytes[length] - trail),
			}
		}
		weight = truncateWeight(weight, length-1)
	}
	if weight < 0xff000000 {
		middle.start = incWeightTrail(weight, w.middleLength)
	} else {
		middle.start = 0xffffffff
	}
	weight = upperLimit
	for length := upperLength; length > w.middleLength; length-- {
		if trail := weightTrail(weight, length); trail > w.minBytes[length] {
			upper[length] = weightRange{
				start:  setWeightTrail(weight, length, w.minBytes[length]),
				end:    decWeightTrail(weight, length),
				length: length,
				count:  int(trail - w.minBytes[length]),
			}
		}
		weight = truncateWeight(weight, length-1)
	}
	middle.end = decWeightTrail(weight, w.middleLength)
	middle.length = w.middleLength
	if middle.end >= middle.start {
		middle.count = int((middle.end-middle.start)>>(8*(4-w.middleLength))) + 1
	} else {
		// Without a middle range, merge the overlapping ranges.
		for length := 4; length > w.middleLength; length-- {
			if lower[length].count == 0 || upper[length].count == 0 {
				continue
			}
			lowerEnd := lower[length].end
			upperStart := upper[length].start
			merged := false
			switch {
			case lowerEnd > upperStart:
				lower[length].end = upper[length].end
				lower[length].count = int(weightTrail(lower[length].end, length)) -
					int(weightTrail(lower[length].start, length)) + 1
				merged = true
			case lowerEnd < upperStart && w.incWeight(lowerEnd, length) == upperStart:
				lower[length].end = upper[length].end
				lower[length].count += upper[length].count
				merged = true
			}
			if merged {
				upper[length].count = 0
				for length--; length > w.middleLength; length-- {
					lower[length].count = 0
					upper[length].count = 0
				}
				break
			}
		}
	}
	w.ranges = w.ranges[:0]
	if middle.count > 0 {
		w.ranges = append(w.ranges, middle)
	}
	for length := w.middleLength + 1; length <= 4; length++ {
		// Upper first, so that the middle range is more likely to be used first.
		if upper[length].count > 0 {
			w.ranges = append(w.ranges, upper[length])
		}
		if lower[length].count > 0 {
			w.ranges = append(w.ranges, lower[length])
		}
	}
	return len(w.ranges) > 0
}

func (w *weights) allocInShortRanges(n, minLength int) bool {
	for i := 0; i < len(w.ranges) && w.ranges[i].length <= minLength+1; i++ {
		if n <= w.ranges[i].count {
			if w.ranges[i].length > minLength {
				w.ranges[i].count = n
			}
			w.ranges = w.ranges[:i+1]
			slices.SortFunc(w.ranges, func(a, b weightRange) int {
				return int(int64(a.start) - int64(b.start))
			})
			return true
		}
		n -= w.ranges[i].count
	}
	return false
}

func (w *weights) allocInMinLengthRanges(n, minLength int) bool {
	count := 0
	minLengthRanges := 0
	for minLengthRanges < len(w.ranges) && w.ranges[minLengthRanges].length == minLength {
		count += w.ranges[minLengthRanges].count
		minLengthRanges++
	}
	nextCountBytes := w.countBytes(minLength + 1)
	if n > count*nextCountBytes {
		return false
	}
	start, end := w.ranges[0].start, w.ranges[0].end
	for _, r := range w.ranges[1:minLengthRanges] {
		start = min(start, r.start)
		end = max(end, r.end)
	}
	// Lengthen count2 weights and keep count1 of minLength.
	count2 := (n - count) / (nextCountBytes - 1)
	count1 := count - count2
	if count2 == 0 || count1+count2*nextCountBytes < n {
		count2++
		count1--
	}
	w.ranges[0].start = start
	if count1 == 0 {
		w.ranges[0].end = end
		w.ranges[0].count = count
		w.lengthenRange(&w.ranges[0])
		w.ranges = w.ranges[:1]
		return true
	}
	w.ranges[0].end = w.incWeightByOffset(start, minLength, count1-1)
	w.ranges[0].count = count1
	if len(w.ranges) < 2 {
		w.ranges = append(w.ranges, weightRange{})
	}
	w.ranges[1] = weightRange{
		start:  w.incWeight(w.ranges[0].end, minLength),
		end:    end,
		length: minLength,
		count:  count2,
	}
	w.lengthenRange(&w.ranges[1])
	w.ranges = w.ranges[:2]
	return true
}

// alloc prepares n weights between the limits for next.
func (w *weights) alloc(lowerLimit, upperLimit uint32, n int) bool {
	if !w.getWeightRanges(lowerLimit, upperLimit) {
		return false
	}
	for {
		minLength := w.ranges[0].length
		if w.allocInShortRanges(n, minLength) {
			return true
		}
		if minLength == 4 {
			return false
		}
		if w.allocInMinLengthRanges(n, minLength) {
			return true
		}
		// Lengthen the shortest ranges and try again.
		for i := 0; i < len(w.ranges) && w.ranges[i].length == minLength; i++ {
			w.lengthenRange(&w.ranges[i])
		}
	}
}

// next returns the next allocated weight, or 0xffffffff after the last.
func (w *weights) next() uint32 {
	if len(w.ranges) == 0 {
		return 0xffffffff
	}
	r := &w.ranges[0]
	weight := r.start
	if r.count--; r.count == 0 {
		w.ranges = w.ranges[1:]
	} else {
		r.start = w.incWeight(weight, r.length)
	}
	return weight
}
