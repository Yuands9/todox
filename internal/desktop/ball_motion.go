package desktop

import "time"

const BallScaleDuration = 230 * time.Millisecond

// BallScaleMotion changes targets without interrupting the current scale.
type BallScaleMotion struct {
	from, to float64
	started  time.Time
}

func (motion *BallScaleMotion) Set(now time.Time, target float64) {
	if motion.to != target {
		motion.from, motion.to, motion.started = motion.Value(now), target, now
	}
}

func (motion *BallScaleMotion) Value(now time.Time) float64 {
	if motion.from == motion.to {
		return motion.to
	}
	duration := BallScaleDuration
	if motion.to < 0 {
		duration = 110 * time.Millisecond
	}
	elapsed := now.Sub(motion.started)
	if elapsed >= duration {
		return motion.to
	}
	return motion.from + (motion.to-motion.from)*smoothstep(float64(elapsed)/float64(duration))
}
