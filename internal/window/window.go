// Package window wraps GLFW window creation and the OpenGL context.
package window

import (
	"fmt"

	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

// Window owns the GLFW window and its OpenGL 4.1 core context.
type Window struct {
	handle *glfw.Window

	// Windowed geometry saved across fullscreen switches.
	winX, winY, winW, winH int
	fullscreen             bool
	vsync                  bool

	// Framebuffer size cached via callback: querying GLFW each frame
	// allocates (cgo out-params escape to the heap).
	fbW, fbH int
}

// New initializes GLFW, creates a window with an OpenGL 4.1 core profile
// context and loads the OpenGL function pointers. Must be called from the
// main OS thread (runtime.LockOSThread in the caller's init).
func New(width, height int, title string) (*Window, error) {
	if err := glfw.Init(); err != nil {
		return nil, fmt.Errorf("glfw init: %w", err)
	}

	glfw.WindowHint(glfw.ContextVersionMajor, 4)
	glfw.WindowHint(glfw.ContextVersionMinor, 1)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True) // required on macOS
	glfw.WindowHint(glfw.Samples, 4)

	handle, err := glfw.CreateWindow(width, height, title, nil, nil)
	if err != nil {
		glfw.Terminate()
		return nil, fmt.Errorf("create window: %w", err)
	}
	handle.MakeContextCurrent()

	if err := gl.Init(); err != nil {
		glfw.Terminate()
		return nil, fmt.Errorf("gl init: %w", err)
	}

	w := &Window{handle: handle}
	w.fbW, w.fbH = handle.GetFramebufferSize()
	handle.SetFramebufferSizeCallback(func(_ *glfw.Window, fw, fh int) {
		w.fbW, w.fbH = fw, fh
	})
	return w, nil
}

// Handle exposes the underlying GLFW window for callback registration.
func (w *Window) Handle() *glfw.Window { return w.handle }

// GLVersion reports the version string of the created context.
func (w *Window) GLVersion() string {
	return gl.GoStr(gl.GetString(gl.VERSION))
}

// FramebufferSize returns the current framebuffer size in pixels (cached,
// allocation-free).
func (w *Window) FramebufferSize() (int, int) {
	return w.fbW, w.fbH
}

func (w *Window) ShouldClose() bool { return w.handle.ShouldClose() }

// SwapAndPoll presents the back buffer and processes pending events.
func (w *Window) SwapAndPoll() {
	w.handle.SwapBuffers()
	glfw.PollEvents()
}

// SetVSync switches buffer-swap synchronization on or off.
func (w *Window) SetVSync(on bool) {
	w.vsync = on
	if on {
		glfw.SwapInterval(1)
	} else {
		glfw.SwapInterval(0)
	}
}

// VSync reports the current swap-interval state.
func (w *Window) VSync() bool { return w.vsync }

// ToggleFullscreen fills the monitor the window is mostly on and back,
// restoring the previous windowed position and size.
func (w *Window) ToggleFullscreen() {
	if w.fullscreen {
		w.handle.SetMonitor(nil, w.winX, w.winY, w.winW, w.winH, 0)
		w.fullscreen = false
	} else {
		w.winX, w.winY = w.handle.GetPos()
		w.winW, w.winH = w.handle.GetSize()
		mon := w.currentMonitor()
		mode := mon.GetVideoMode()
		w.handle.SetMonitor(mon, 0, 0, mode.Width, mode.Height, mode.RefreshRate)
		w.fullscreen = true
	}
	// SetMonitor resets the swap interval on some platforms.
	w.SetVSync(w.vsync)
}

// Terminate destroys the window and shuts down GLFW.
func (w *Window) Terminate() {
	w.handle.Destroy()
	glfw.Terminate()
}

// currentMonitor returns the monitor showing most of the window.
func (w *Window) currentMonitor() *glfw.Monitor {
	monitors := glfw.GetMonitors()
	areas := make([]rect, len(monitors))
	for i, m := range monitors {
		x, y := m.GetPos()
		mode := m.GetVideoMode()
		areas[i] = rect{x, y, mode.Width, mode.Height}
	}
	if i := mostOverlap(rect{w.winX, w.winY, w.winW, w.winH}, areas); i >= 0 {
		return monitors[i]
	}
	return glfw.GetPrimaryMonitor()
}

type rect struct{ x, y, w, h int }

// mostOverlap returns the index of the area sharing the most pixels with win,
// or -1 if none does.
func mostOverlap(win rect, areas []rect) int {
	best, bestSize := -1, 0
	for i, a := range areas {
		dx := min(win.x+win.w, a.x+a.w) - max(win.x, a.x)
		dy := min(win.y+win.h, a.y+a.h) - max(win.y, a.y)
		if dx > 0 && dy > 0 && dx*dy > bestSize {
			best, bestSize = i, dx*dy
		}
	}
	return best
}
