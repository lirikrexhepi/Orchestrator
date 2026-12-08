//go:build !windows

package main

type systemTray struct{}

func (a *App) startTray() {}
func (a *App) stopTray()  {}
