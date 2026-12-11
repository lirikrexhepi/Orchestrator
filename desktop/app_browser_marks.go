package main

import "composer/internal/browser"

func (a *App) BrowserSetUserMarks(id string, marks []browser.UserMark) error {
	if a.browsers == nil {
		return nil
	}
	return a.browsers.SetUserMarks(id, marks)
}
