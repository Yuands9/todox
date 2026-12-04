//go:build windows || darwin

package main

import (
	"math"
	"time"

	"todox/internal/desktop"
)

const popupFadeDuration = 150 * time.Millisecond

type popupFade struct {
	opacity uint8
	cancel  func()
}

func (fade *popupFade) stop() {
	if fade.cancel != nil {
		fade.cancel()
		fade.cancel = nil
	}
}

func (fade *popupFade) start(m *model, title string, target uint8, done func()) {
	fade.stop()
	from, started := fade.opacity, time.Now()
	var update func()
	update = func() {
		fade.cancel = nil
		progress := min(1, float64(time.Since(started))/float64(popupFadeDuration))
		if !m.settings.BallAnimations || from == target {
			progress = 1
		}
		eased := progress * progress * (3 - 2*progress)
		opacity := uint8(math.Round(float64(from) + (float64(target)-float64(from))*eased))
		if opacity != 0 && desktop.SetCurrentThreadWindowOpacity(title, opacity) {
			fade.opacity = opacity
		}
		if progress < 1 {
			fade.cancel = m.application.PostAfter(16*time.Millisecond, update)
		} else if done != nil {
			done()
		}
	}
	update()
}
