//go:build !windows

package slow

import "errors"

func Look(string) (Reading, error) { return Reading{}, errors.New("faqat Windows uçun") }
