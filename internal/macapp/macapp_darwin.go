package macapp

/*
#cgo CFLAGS: -fno-objc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
#include "macapp_darwin.h"
*/
import "C"

import "unsafe"

// Handler receives what happens in the UI. Its methods run on the main thread
// and must not block it, except WillTerminate, which may block briefly.
type Handler interface {
	Ready()
	WindowClosed(id int)
	OpenDirectory(path string)
	Reopen()
	WillTerminate()
}

var handler Handler

// Run starts the Cocoa app and never returns: quitting exits the process after
// h.WillTerminate. Call it on the main thread (runtime.LockOSThread in init).
// icon is a PNG for the Dock: a bare executable has no bundle to carry one.
func Run(h Handler, icon []byte) {
	handler = h
	C.puiRun(unsafe.Pointer(&icon[0]), C.int(len(icon)))
}

// OpenWindow opens a window on url. Its frame is remembered under frameName.
func OpenWindow(id int, title, url, frameName string) {
	t, u, f := C.CString(title), C.CString(url), C.CString(frameName)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(u))
	defer C.free(unsafe.Pointer(f))
	C.puiOpenWindow(C.int(id), t, u, f)
}

// FocusWindow brings a window forward.
func FocusWindow(id int) { C.puiFocusWindow(C.int(id)) }

// ShowError shows an alert.
func ShowError(message string) {
	m := C.CString(message)
	defer C.free(unsafe.Pointer(m))
	C.puiShowError(m)
}

// ChooseDirectory shows the open panel; the result goes to Handler.OpenDirectory.
func ChooseDirectory() { C.puiChooseDirectory() }

// Terminate quits the app.
func Terminate() { C.puiTerminate() }

// Evaluate runs JavaScript in a window, for development checks.
func Evaluate(id int, script string) {
	s := C.CString(script)
	defer C.free(unsafe.Pointer(s))
	C.puiEvaluate(C.int(id), s)
}

// Snapshot writes a window's web content to a PNG file, for development checks.
func Snapshot(id int, path string) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	C.puiSnapshot(C.int(id), p)
}

//export goReady
func goReady() { handler.Ready() }

//export goWindowClosed
func goWindowClosed(id C.int) { handler.WindowClosed(int(id)) }

//export goOpenDirectory
func goOpenDirectory(path *C.char) { handler.OpenDirectory(C.GoString(path)) }

//export goReopen
func goReopen() { handler.Reopen() }

//export goWillTerminate
func goWillTerminate() { handler.WillTerminate() }
