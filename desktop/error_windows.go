package main

import (
	"syscall"
	"unsafe"
)

func showError(message string) {
	title, _ := syscall.UTF16PtrFromString("JMA Weather Map")
	body, _ := syscall.UTF16PtrFromString(message)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
}
