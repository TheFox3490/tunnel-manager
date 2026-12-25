package main

import (
	"fyne.io/fyne/v2"
	"time"
)

// The timer retains a pasteboard generation only, never the copied value.
type secretClipboard struct {
	timer      *time.Timer
	release    func()
	onClear    func()
	generation uint64
}

func (c *secretClipboard) clear() {
	c.generation++
	if c.onClear != nil {
		c.onClear()
		c.onClear = nil
	}
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if c.release != nil {
		c.release()
		c.release = nil
	}
}

func (c *secretClipboard) copy(value []byte) bool {
	release := putSecret(value)
	if release == nil {
		return false
	}
	c.clear()
	c.release = release
	var timer *time.Timer
	timer = time.AfterFunc(time.Minute, func() {
		fyne.Do(func() {
			if c.timer == timer {
				c.clear()
			}
		})
	})
	c.timer = timer
	return true
}
