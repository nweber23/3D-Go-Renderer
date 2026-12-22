package objparser

import (
	"fmt"
	"path/filepath"
	"strings"
)

// parseMTL parses a .mtl file. Texture paths (map_Kd) are resolved relative
// to dir. Unknown directives are ignored: only Ka/Kd/Ks/Ns/d/Tr and the
// diffuse and normal maps matter to the renderer.
func parseMTL(data []byte, dir string) (map[string]Material, error) {
	mats := make(map[string]Material)
	var cur *Material

	flush := func() {
		if cur != nil {
			mats[cur.Name] = *cur
		}
	}

	lineNo := 0
	for _, raw := range strings.Split(string(data), "\n") {
		lineNo++
		line := strings.TrimSpace(raw)
		if line == "" || line[0] == '#' {
			continue
		}
		fields := strings.Fields(line)
		if fields[0] == "newmtl" {
			if len(fields) < 2 {
				warn(lineNo, "newmtl without a name")
				continue
			}
			flush()
			m := DefaultMaterial()
			m.Name = restOfLine(line)
			m.MapKd = ""
			cur = &m
			continue
		}
		if cur == nil {
			continue // directives before the first newmtl
		}
		switch fields[0] {
		case "Ka":
			if v, ok := parseVec3(fields[1:]); ok {
				cur.Ka = v
			} else {
				warn(lineNo, "malformed Ka %q", line)
			}
		case "Kd":
			if v, ok := parseVec3(fields[1:]); ok {
				cur.Kd = v
			} else {
				warn(lineNo, "malformed Kd %q", line)
			}
		case "Ks":
			if v, ok := parseVec3(fields[1:]); ok {
				cur.Ks = v
			} else {
				warn(lineNo, "malformed Ks %q", line)
			}
		case "Ns":
			if f, ok := parseFloat(fields[1:]); ok {
				cur.Ns = f
			} else {
				warn(lineNo, "malformed Ns %q", line)
			}
		case "d", "Tr":
			if f, ok := parseFloat(fields[1:]); ok {
				if fields[0] == "Tr" {
					f = 1 - f
				}
				cur.Opacity = min(max(f, 0), 1)
			} else {
				warn(lineNo, "malformed %s %q", fields[0], line)
			}
		case "map_Kd":
			if path := texturePath(restOfLine(line), dir); path != "" {
				cur.MapKd = path
			}
		case "map_Bump", "map_bump", "bump", "norm":
			if path := texturePath(restOfLine(line), dir); path != "" {
				cur.MapBump = path
			}
		}
	}
	flush()
	if len(mats) == 0 {
		return nil, fmt.Errorf("objparser: mtl defines no materials")
	}
	return mats, nil
}

// mapOptions is how many values each texture option takes; a negative count
// means "up to that many numbers".
var mapOptions = map[string]int{
	"-blendu": 1, "-blendv": 1, "-boost": 1, "-bm": 1, "-cc": 1, "-clamp": 1,
	"-imfchan": 1, "-texres": 1, "-type": 1, "-mm": 2, "-o": -3, "-s": -3, "-t": -3,
}

// texturePath skips the options of a map statement and resolves the file
// name, which may contain spaces, against the .mtl directory.
func texturePath(args, dir string) string {
	for {
		option, rest := cutField(args)
		n, known := mapOptions[option]
		if !known {
			break
		}
		args = rest
		for i := 0; i < max(n, -n); i++ {
			value, rest := cutField(args)
			if _, ok := parseFloat([]string{value}); n < 0 && !ok {
				break
			}
			args = rest
		}
	}
	if args == "" {
		return ""
	}
	name := strings.ReplaceAll(args, `\`, "/") // files written on Windows
	if filepath.IsAbs(name) {
		return name
	}
	return dir + "/" + name
}
