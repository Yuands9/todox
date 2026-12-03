package desktop

import (
	"bytes"
	"testing"
	"time"
)

func TestTaskReactionFrames(t *testing.T) {
	const size = 48
	for _, appearance := range testBallAppearances() {
		for _, light := range []bool{true, false} {
			render := func(r BallReaction, phase float64) []byte {
				pixels := make([]byte, size*size*4)
				DrawDesktopBall(pixels, size, light, false, appearance, 0, 0, 0, 0, r, phase)
				return pixels
			}
			idle := render(0, 0)
			poses := [][]byte{idle}
			for _, r := range []BallReaction{BallStarted, BallStepCompleted, BallCompleted, BallPaused} {
				middle := render(r, .5)
				for _, previous := range poses {
					if bytes.Equal(previous, middle) {
						t.Fatalf("%+v light=%v: indistinguishable reaction %d", appearance, light, r)
					}
				}
				poses = append(poses, middle)
				if bytes.Equal(render(r, .18), middle) || !bytes.Equal(render(r, 1), idle) || r.Duration() <= 0 || r.Duration() > time.Second {
					t.Fatalf("%+v: reaction %d did not animate and settle", appearance, r)
				}
			}
		}
	}
}

func TestBallPixels(t *testing.T) {
	for _, size := range []int{48, 60, 72, 96} {
		for _, light := range []bool{false, true} {
			for _, appearance := range testBallAppearances() {
				for pose := eyesRelaxed; pose <= eyesHappy; pose++ {
					art := newBallArtwork(light, true, appearance, ballFace{pose: pose, lookY: .2})
					if art.pixel(0, 0, size) != 0 || art.pixel(size-1, size-1, size) != 0 {
						t.Fatalf("%d px ball has opaque corners", size)
					}
					if alpha := art.pixel(size/2, size/2, size) >> 24; alpha < 220 || (appearance.Material == BallClassic && alpha != 255) {
						t.Fatalf("%d px ball has an invalid center alpha: %d", size, alpha)
					}
				}
			}
		}
	}
}

func testBallAppearances() []BallAppearance {
	var appearances []BallAppearance
	for material := BallClassic; material <= BallIceMist; material++ {
		for eyes := BallEyesBean; eyes <= BallEyesPixel; eyes++ {
			appearances = append(appearances, BallAppearance{Material: material, Eyes: eyes})
		}
	}
	return appearances
}

func TestBallAppearanceArtwork(t *testing.T) {
	var previews [][]byte
	for _, appearance := range testBallAppearances() {
		preview := BallPreview(48, false, appearance)
		for _, existing := range previews {
			if bytes.Equal(existing, preview) {
				t.Fatalf("appearance %v reused another combination's artwork", appearance)
			}
		}
		previews = append(previews, preview)
	}
	celebrating := newBallArtwork(false, false, BallAppearance{Material: BallPearl, Eyes: BallEyesArc}, ballFace{pose: eyesHappy, sparkle: 1})
	if len(celebrating.marks) < 3 {
		t.Fatal("manga celebration is missing its star")
	}
}

func TestBallAppearanceMotionPreview(t *testing.T) {
	if ParseBallAppearance("", "") != (BallAppearance{}) ||
		ParseBallAppearance("pearl", "b") != (BallAppearance{Material: BallPearl, Eyes: BallEyesArc}) ||
		ParseBallAppearance("ceramic-key", "b") != (BallAppearance{Material: BallCeramicKey, Eyes: BallEyesArc}) {
		t.Fatal("appearance or independently selected eyes were not parsed")
	}
	for _, appearance := range testBallAppearances() {
		left := BallMotionPreview(64, false, appearance, -1, 0, 200*time.Millisecond, 1)
		right := BallMotionPreview(64, false, appearance, 1, 0, 200*time.Millisecond, 1)
		celebrating := BallMotionPreview(64, false, appearance, 1, 0, BallPreviewFollowTime+300*time.Millisecond, 1)
		settled := BallMotionPreview(64, false, appearance, 1, 0, BallPreviewDuration, 1)
		resting := BallMotionPreview(64, false, appearance, 1, 0, 200*time.Millisecond, 0)
		if bytes.Equal(left, right) || bytes.Equal(right, celebrating) || !bytes.Equal(settled, right) ||
			!bytes.Equal(resting, BallPreview(64, false, appearance)) {
			t.Fatalf("appearance %v did not follow, celebrate once and return to rest", appearance)
		}
	}
}

func TestCeramicKeyUsesNonCircularOutline(t *testing.T) {
	// The shoulder is wider than a circle, and the extreme corner is still transparent.
	if ballBodyDistance(BallCeramicKey, .84, -.68) <= 0 ||
		ballBodyDistance(BallClassic, .84, -.68) >= 0 ||
		ballBodyDistance(BallCeramicKey, 1, -.90) >= 0 {
		t.Fatal("ceramic key outline lost its rounded shoulder or corner")
	}
}

func TestCompanionClickOutline(t *testing.T) {
	for _, point := range []struct {
		material BallMaterial
		x, y     float64
		inside   bool
	}{
		{BallCat, -.58, -.87, true},
		{BallCat, .58, -.87, true},
		{BallCat, 0, -.88, false},
		{BallCat, -.75, -.89, false},
		{BallCat, .75, -.89, false},
		{BallCat, -.94, .08, true},
		{BallCat, .94, .08, true},
		{BallCat, -.83, .65, false},
		{BallCat, .83, .65, false},
		{BallCat, 0, .89, true},
		{BallJellyGhost, 0, .83, true},
		{BallLayeredMochi, 0, .98, false},
		{BallWhiteSatin, 0, .84, true},
		{BallWhiteSatin, .92, -.83, false}, // The sparkle is decorative.
		{BallIceMist, .82, -.59, true},
		{BallIceMist, 1.09, .57, false}, // The mist is decorative.
	} {
		if (ballBodyDistance(point.material, point.x, point.y) >= 0) != point.inside {
			t.Errorf("material %v has the wrong hit outline at (%g, %g)", point.material, point.x, point.y)
		}
	}
}

func TestBallHoverGrowsAboveItsShadow(t *testing.T) {
	const size = 64
	for material := BallClassic; material <= BallPearl; material++ {
		appearance := BallAppearance{Material: material}
		idle := newBallArtwork(false, false, appearance, ballFace{})
		hover := newBallArtwork(false, false, appearance, ballFace{growth: ballHoverGrowth})
		edge := func(art *ballArtwork) int {
			for y := range size {
				if art.pixel(size/2, y, size)>>24 > 170 {
					return y
				}
			}
			return size
		}
		if edge(&hover) >= edge(&idle) {
			t.Errorf("material %v did not grow upward on hover", material)
		}
		if alpha := idle.pixel(size/2, 59, size) >> 24; alpha == 0 || alpha > 44 {
			t.Errorf("material %v has no translucent contact shadow: %d", material, alpha)
		}
	}
}
