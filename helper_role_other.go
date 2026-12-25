//go:build !darwin

package main

// runAsHelper does nothing: elsewhere the helper is a program of its own.
func runAsHelper() {}
