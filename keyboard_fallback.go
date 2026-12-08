//go:build !cgo

package main

type nativeKeyboard struct{}

func newNativeKeyboard(string) *nativeKeyboard                { return nil }
func (*nativeKeyboard) close()                                {}
func (*nativeKeyboard) update(uint32, uint32, uint32, uint32) {}
func (*nativeKeyboard) keyRune(uint32) (rune, bool)           { return 0, false }
func (*nativeKeyboard) repeats(uint32) bool                   { return false }
