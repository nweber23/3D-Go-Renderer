package main

import (
	"log"

	"github.com/go-gl/glfw/v3.3/glfw"

	"scop/internal/camera"
	"scop/internal/mathgl"
	"scop/internal/renderer"
)

const (
	orbitSensitivity = 0.005 // radians per pixel dragged
	lookSensitivity  = 0.002 // radians per pixel in fly mode
)

// handleInput applies this frame's key presses and held input.
func (a *app) handleInput(dt float32) {
	a.handleToggles()
	a.handleModelKeys()
	a.handleCamera(dt)

	in := a.input
	turn := lightSpeed * dt
	a.light.turn(in.Axis(glfw.KeyPeriod, glfw.KeyComma)*turn, in.Axis(glfw.KeyRightBracket, glfw.KeyLeftBracket)*turn)

	// Object translation on all three axes, both directions.
	step := a.maxExtent * 0.5 * dt
	a.offset[0] += (in.Axis(glfw.KeyRight, glfw.KeyLeft) + in.Axis(glfw.KeyL, glfw.KeyJ)) * step
	a.offset[1] += (in.Axis(glfw.KeyUp, glfw.KeyDown) + in.Axis(glfw.KeyI, glfw.KeyK)) * step
	a.offset[2] += in.Axis(glfw.KeyU, glfw.KeyO) * step

	in.EndFrame()
}

func (a *app) handleToggles() {
	in := a.input
	if in.Pressed(glfw.KeyEscape) {
		a.win.Handle().SetShouldClose(true)
	}
	if in.Pressed(glfw.KeyT) {
		a.fade.toggle()
	}
	if in.Pressed(glfw.KeyM) {
		a.toggleSmooth()
	}
	if in.Pressed(glfw.KeyV) {
		a.bumps = !a.bumps
	}
	if in.Pressed(glfw.KeyP) {
		a.paused = !a.paused
	}
	if in.Pressed(glfw.KeyN) {
		a.shadeMode = (a.shadeMode + 1) % shadeModes
	}
	if in.Pressed(glfw.KeyB) {
		a.setBackground((a.bgIdx + 1) % len(backgrounds))
	}
	if in.Pressed(glfw.KeyF) {
		a.wireframe = !a.wireframe
	}
	if in.Pressed(glfw.KeyF1) {
		a.showFPS = !a.showFPS
	}
	if in.Pressed(glfw.KeyF2) {
		a.win.SetVSync(!a.win.VSync())
	}
	if in.Pressed(glfw.KeyF11) {
		a.win.ToggleFullscreen()
	}
	if in.Pressed(glfw.KeyF12) {
		w, h := a.win.FramebufferSize()
		if name, err := renderer.Screenshot(w, h); err != nil {
			log.Print(err)
		} else {
			log.Printf("saved %s", name)
		}
	}
}

func (a *app) handleModelKeys() {
	if a.input.Pressed(glfw.KeyTab) {
		if path, ok := a.models.next(a.pending); ok {
			a.switchTo(path)
		}
	}
	for _, path := range a.dropped {
		a.switchTo(path)
	}
	a.dropped = a.dropped[:0]
}

func (a *app) handleCamera(dt float32) {
	in, cam := a.input, a.cam
	if in.Pressed(glfw.KeyC) {
		cam.ToggleMode()
		cursor := glfw.CursorNormal
		if cam.Mode() == camera.Fly {
			cursor = glfw.CursorDisabled
		}
		a.win.Handle().SetInputMode(glfw.CursorMode, cursor)
		in.ResetMouse()
	}
	if in.Pressed(glfw.KeyR) {
		cam.Reset()
		a.light = defaultLight()
		a.offset, a.angle = mathgl.Vec3{}, 0
		a.win.Handle().SetInputMode(glfw.CursorMode, glfw.CursorNormal)
		in.ResetMouse()
	}

	dx, dy := in.MouseDelta()
	if cam.Mode() == camera.Fly {
		cam.Look(-dx*lookSensitivity, -dy*lookSensitivity)
		cam.Move(
			in.Axis(glfw.KeyW, glfw.KeyS),
			in.Axis(glfw.KeyD, glfw.KeyA),
			in.Axis(glfw.KeySpace, glfw.KeyLeftControl),
			dt,
		)
		return
	}
	switch {
	case in.Panning():
		cam.Pan(dx, dy)
	case in.Dragging():
		cam.Orbit(-dx*orbitSensitivity, -dy*orbitSensitivity)
	}
	if s := in.Scroll(); s != 0 {
		cam.Zoom(s)
	}
}
