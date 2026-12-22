// Command scop renders Wavefront .obj models with OpenGL.
package main

import (
	"log"
	"runtime"
)

func init() {
	// OpenGL and GLFW require all calls on the main OS thread.
	runtime.LockOSThread()
}

func main() {
	log.SetPrefix("scop: ")
	opts, err := parseOptions()
	if err != nil {
		log.Fatal(err)
	}
	if err := run(opts); err != nil {
		log.Fatal(err)
	}
}
