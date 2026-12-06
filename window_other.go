//go:build !windows

package main

func openWindow(url string) { browserMode(url) }
