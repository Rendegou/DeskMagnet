package nativeui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// after schedules fn on the UI thread using the window's own timer, so the
// Tester's clock advances it (Context.After). Callers on other goroutines
// dispatch through Post first.
func (c *Controller) after(d time.Duration, fn func()) func() {
	if c.uiCtx != nil {
		return c.uiCtx.After(d, fn)
	}
	t := time.AfterFunc(d, func() { c.Post(fn) })
	return func() { t.Stop() }
}

// reduceMotion reports the desktop's reduced-motion preference.
func (c *Controller) reduceMotion() bool {
	return c.uiCtx != nil && c.uiCtx.Preferences().ReduceMotion
}

// cancelTimer stops a timer scheduled by after, if any.
func cancelTimer(t *func()) {
	if *t != nil {
		(*t)()
		*t = nil
	}
}

// headerCrossAttrs is the original headerCrossIn keyframe: fade in while
// settling from -6px above with --spring-open.
func headerCrossAttrs(a ui.Animation, delay time.Duration) []s.Attr {
	if delay > 0 {
		a.Delay = delay
	}
	return []s.Attr{
		ui.Animate(&ui.Transition{Animation: a, Opacity: true, Pose: true, ExitDuration: 140 * time.Millisecond, ExitEase: ui.EaseOut, ExitDelay: -1}),
		s.Enter(s.Opacity(0), s.Y(-U6)),
		s.Exit(s.Opacity(0)),
	}
}

func (c *Controller) applyAttrs(el ui.Element, attrs []s.Attr) ui.Element {
	if len(attrs) == 0 {
		return el
	}
	return el.Style(attrs...)
}

// pulsingDot renders the breathing dot used by inbox / hotkey recorder / pc dock.
func pulsingDot(size float32, color s.Color, period time.Duration) ui.Element {
	sx := ui.Keyframes([]ui.Keyframe{
		{At: 0, Value: 1},
		{At: period / 2, Value: 0.75, Ease: ui.EaseInOut},
		{At: period, Value: 1, Ease: ui.EaseInOut},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
	op := ui.Keyframes([]ui.Keyframe{
		{At: 0, Value: 1},
		{At: period / 2, Value: 0.35, Ease: ui.EaseInOut},
		{At: period, Value: 1, Ease: ui.EaseInOut},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
	return ui.Box().Style(
		s.Size(size),
		s.Radius(PillRadius),
		s.Background(color),
		s.NoShrink(true),
		ui.LivePose(ui.AnimatedPose{Scale: sx}),
		ui.LiveOpacity(op),
	)
}

// keyframesPulse builds a looping scale+opacity animation pair (1 -> lo -> 1).
func keyframesPulse(period time.Duration, loScale, loOpacity float32) (*ui.Animated, *ui.Animated) {
	sx := ui.Keyframes([]ui.Keyframe{
		{At: 0, Value: 1},
		{At: period / 2, Value: loScale, Ease: ui.EaseInOut},
		{At: period, Value: 1, Ease: ui.EaseInOut},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	op := ui.Keyframes([]ui.Keyframe{
		{At: 0, Value: 1},
		{At: period / 2, Value: loOpacity, Ease: ui.EaseInOut},
		{At: period, Value: 1, Ease: ui.EaseInOut},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
	return sx, op
}
