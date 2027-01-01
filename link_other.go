//go:build !windows

package main

import "fmt"

// makeLink writes the same facts as text, so that the rest can be tested here.
func makeLink(p string, l Link) error {
	return write(p, fmt.Appendf(nil, "%s\n%s\n%s\n", l.target, l.arguments, l.folder))
}
