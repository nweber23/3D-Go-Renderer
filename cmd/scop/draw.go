package main

import (
	"math"

	"github.com/go-gl/gl/v4.1-core/gl"

	"scop/internal/mathgl"
	"scop/internal/renderer"
)

var lightDir = mathgl.Vec3{0.4, 0.7, 0.6}.Normalize()

// modelMatrix spins the model around its own central vertical axis, then
// applies the user translation.
func (a *app) modelMatrix() mathgl.Mat4 {
	center := a.glMesh.Center()
	return mathgl.Translate(a.offset).
		Mul(mathgl.Translate(center)).
		Mul(mathgl.RotateY(a.angle)).
		Mul(a.opts.upRot).
		Mul(mathgl.Translate(center.Scale(-1)))
}

func (a *app) draw() {
	fbW, fbH := a.win.FramebufferSize()
	gl.Viewport(0, 0, int32(fbW), int32(fbH))
	aspect := float32(fbW) / float32(max(fbH, 1))
	proj := mathgl.Perspective(math.Pi/4, aspect, 0.01*a.maxExtent, 100*a.maxExtent)
	view := a.cam.View()
	model := a.modelMatrix()

	gl.Clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)

	// Frustum-cull the model's world-space bounding box.
	pv := proj.Mul(view)
	var planes [6]mathgl.Vec4
	renderer.ExtractFrustum(&pv, &planes)
	wmin, wmax := worldAABB(&model, a.glMesh.BBoxMin, a.glMesh.BBoxMax)
	if renderer.AABBVisible(&planes, wmin, wmax) {
		s := a.shader
		s.Use()
		s.SetMat4("model", &model)
		s.SetMat4("view", &view)
		s.SetMat4("proj", &proj)
		s.SetInt("hasNormals", b2i(a.smooth))
		s.SetVec3("lightDir", lightDir)
		s.SetVec3("viewPos", a.cam.Eye())
		s.SetFloat("mixFactor", a.fade.value())
		s.SetInt("tex", 0)
		s.SetInt("normalMap", 1)
		s.SetInt("shadeMode", a.shadeMode)
		gl.ActiveTexture(gl.TEXTURE0)
		a.drawMesh(&model)
	} else {
		a.stats.culled++
	}

	if a.showFPS && a.opts.recordDir == "" {
		a.overlay.Draw(a.stats.text, fbW, fbH)
	}
}

func (a *app) drawMesh(model *mathgl.Mat4) {
	a.glMesh.Bind()
	if !a.wireframe {
		a.drawGroups(model)
		return
	}
	// Solid pass pushed back slightly so the line pass on top cannot
	// z-fight with it.
	gl.Enable(gl.POLYGON_OFFSET_FILL)
	gl.PolygonOffset(1, 1)
	a.drawGroups(model)
	gl.Disable(gl.POLYGON_OFFSET_FILL)

	gl.PolygonMode(gl.FRONT_AND_BACK, gl.LINE)
	a.shader.SetInt("wireframePass", 1)
	a.glMesh.DrawAll()
	gl.PolygonMode(gl.FRONT_AND_BACK, gl.FILL)
}

// drawGroups renders the opaque material groups, then blends the transparent
// ones over them from back to front without writing depth.
func (a *app) drawGroups(model *mathgl.Mat4) {
	a.shader.SetInt("wireframePass", 0)
	bound := ^uint32(0)
	for i := range a.glMesh.Groups {
		if a.glMesh.Groups[i].Material.Opacity >= 1 {
			a.drawGroup(i, &bound)
		}
	}
	if len(a.blended) == 0 {
		return
	}
	sortBackToFront(a.blended, a.glMesh.Centers, model, a.cam.Eye())
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	gl.DepthMask(false)
	for _, i := range a.blended {
		a.drawGroup(i, &bound)
	}
	gl.DepthMask(true)
	gl.Disable(gl.BLEND)
}

// drawGroup sets one group's uniforms and texture and draws it. Groups are
// sorted by texture at parse time, so rebinds are rare.
func (a *app) drawGroup(i int, bound *uint32) {
	mat := &a.glMesh.Groups[i].Material
	a.shader.SetVec3("matKd", mat.Kd)
	a.shader.SetVec3("matKs", mat.Ks)
	a.shader.SetFloat("matNs", mat.Ns)
	a.shader.SetFloat("opacity", mat.Opacity)
	bump := a.groupBump[i]
	a.shader.SetInt("useNormalMap", b2i(a.bumps && bump != 0))
	if bump != 0 {
		gl.ActiveTexture(gl.TEXTURE1)
		gl.BindTexture(gl.TEXTURE_2D, bump)
		gl.ActiveTexture(gl.TEXTURE0)
	}
	if a.groupTex[i] != *bound {
		gl.BindTexture(gl.TEXTURE_2D, a.groupTex[i])
		*bound = a.groupTex[i]
	}
	a.glMesh.DrawGroup(i)
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}
