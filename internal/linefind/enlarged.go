package linefind

import "image"

const (
	// enlargedRows is the step between the rows that enlarged looks at.
	enlargedRows = 8
	// enlargedStep is the least contrast of a place that enlarged counts.
	enlargedStep = 16
	// enlargedSteps is the fewest such places that can tell a frame was enlarged.
	enlargedSteps = 64
	// enlargedShare is how many of them there are for each that does not fit, at
	// least. Sharp frames have 190 at most, and nearly all fewer than 60.
	enlargedShare = 1000
)

// enlarged reports whether the display server drew frame at half its size and doubled
// it, as macOS does for a screen at 1x. Along a row each pixel is then 3/4 of the
// nearest one drawn and 1/4 of the next. Both pixels of one drawn give its value, each
// with the pixel past it.
func enlarged(frame *image.RGBA, scale float64) bool {
	if scale != 2 {
		return false
	}
	n, off := 0, 0
	for y := enlargedRows / 2; y < frame.Rect.Dy(); y += enlargedRows {
		row := frame.Pix[y*frame.Stride:][:frame.Rect.Dx()*4]
		for x := 9; x+12 < len(row); x += 8 { // green is most of the luma
			a, b, c, d := int(row[x-4]), int(row[x]), int(row[x+4]), int(row[x+8])
			contrast := max(a, b, c, d) - min(a, b, c, d)
			if contrast < enlargedStep {
				continue
			}
			n++
			if left, right := 3*b-a, 3*c-d; max(left-right, right-left) > contrast {
				off++
			}
		}
		if n >= enlargedSteps && off*enlargedShare > 4*n {
			return false
		}
	}
	return n >= enlargedSteps && off*enlargedShare <= n
}
