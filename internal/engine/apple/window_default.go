//go:build !darwin

package apple

// X11 and friends let a normal window sit fully offscreen and keep rendering,
// so the CDP park/minimize pair works as written.
func defaultWindowController() windowController { return cdpWindowController{} }
