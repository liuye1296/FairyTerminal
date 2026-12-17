//go:build !darwin && !windows

package main

import "github.com/egoist/mygo"

func applyWindowBlur(*mygo.Window, int) {}
