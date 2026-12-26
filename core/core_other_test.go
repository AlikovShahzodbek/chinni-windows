//go:build !windows

package core

// born has nothing to do here: away from Windows the time of the last change stands for it.
func (p *pc) born(string, int) {}
