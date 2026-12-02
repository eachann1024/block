//go:build !darwin

package app

import "github.com/egoist/mygo"

// InitTrafficLights is a no-op off macOS.
func InitTrafficLights(*mygo.Window, int, int) {}

func syncTrafficLights(float32) {}
