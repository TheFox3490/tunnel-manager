//go:build !darwin || !cgo || ios

package main

func putSecret([]byte) func() { return nil }
