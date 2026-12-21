//go:build !js

package ui

// maxHistory is how many entries a history holds.
const maxHistory = 100

func getBrowserHistory() browserHistoryStore { return nil }
