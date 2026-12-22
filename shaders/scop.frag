#version 410 core

in vec3 fragPos;
in vec3 vNormal;
in vec2 vUV;

uniform sampler2D normalMap; // tangent space, from map_Bump
uniform int useNormalMap;
uniform int hasNormals;   // 1: use attribute normals; 0: derive flat normals
uniform vec3 lightDir;    // world space, normalized
uniform vec3 viewPos;     // camera eye, world space
uniform vec3 matKd;       // material diffuse (tints the grayscale scheme)
uniform vec3 matKs;       // material specular
uniform float matNs;      // specular exponent
uniform float opacity;    // material d; 1 is opaque
uniform sampler2D tex;
uniform float mixFactor;    // 0 = flat color, 1 = textured (smoothstepped)
uniform int shadeMode;      // 0 faces, 1 normals, 2 uv checker
uniform int wireframePass;  // 1: draw constant-color lines over the model

out vec4 fragColor;

// Lighting is computed in linear light; colors authored for the screen are
// decoded on the way in and the result is re-encoded on the way out.
vec3 toLinear(vec3 c) { return pow(c, vec3(2.2)); }
vec4 encode(vec3 c) { return vec4(pow(c, vec3(1.0 / 2.2)), opacity); }

// mappedNormal bends n by the normal map. The tangent frame comes from
// screen-space derivatives, so meshes need no tangent attributes.
vec3 mappedNormal(vec3 n) {
    vec3 dp1 = dFdx(fragPos), dp2 = dFdy(fragPos);
    vec2 du1 = dFdx(vUV), du2 = dFdy(vUV);
    if (dot(n, viewPos - fragPos) < 0.0) n = -n;
    vec3 dp2perp = cross(dp2, n), dp1perp = cross(n, dp1);
    vec3 t = dp2perp * du1.x + dp1perp * du2.x;
    vec3 b = dp2perp * du1.y + dp1perp * du2.y;
    float len2 = max(dot(t, t), dot(b, b));
    if (len2 <= 0.0) return n;
    float s = inversesqrt(len2);
    vec3 m = texture(normalMap, vUV).xyz * 2.0 - 1.0;
    return normalize(mat3(t * s, b * s, n) * m);
}

void main() {
    if (wireframePass == 1) {
        fragColor = vec4(0.02, 0.02, 0.02, 1.0);
        return;
    }
    // Cut-out textures: see-through texels are holes while textured.
    if (mix(1.0, texture(tex, vUV).a, mixFactor) < 0.5) discard;
    // Per-face grayscale driven by the primitive id: adjacent faces get
    // visibly different shades without duplicating any vertex data.
    float g = 0.3 + 0.6 * fract(float(gl_PrimitiveID) * 0.61803398875);

    // Flat face normal from screen-space derivatives when the mesh ships
    // no vn data. abs() keeps faces lit regardless of winding direction
    // (the raw teapot has inconsistent winding).
    vec3 n = (hasNormals == 1)
        ? normalize(vNormal)
        : normalize(cross(dFdx(fragPos), dFdy(fragPos)));
    if (useNormalMap == 1) n = mappedNormal(n);
    float diff = abs(dot(n, lightDir)) * 0.85 + 0.15;

    // Blinn-Phong specular from the mtl Ks/Ns.
    vec3 h = normalize(lightDir + normalize(viewPos - fragPos));
    vec3 spec = matKs * pow(abs(dot(n, h)), max(matNs, 1.0)) * 0.15;

    // Kd tints the per-face grayscale so mtl colors show while faces stay
    // distinguishable; scaled by 1/0.64 so the default gray keeps the
    // original brightness.
    if (shadeMode == 1) {
        fragColor = vec4(n * 0.5 + 0.5, opacity);
        return;
    }
    if (shadeMode == 2) {
        vec2 c = floor(vUV * 16.0);
        float chk = mod(c.x + c.y, 2.0);
        fragColor = encode(toLinear(vec3(mix(0.15, 0.95, chk))) * diff + spec);
        return;
    }
    vec3 flat_ = toLinear(matKd * (g / 0.64)) * diff + spec;
    vec3 textured = texture(tex, vUV).rgb * diff + spec; // sRGB texture: sampled linear
    fragColor = encode(mix(flat_, textured, mixFactor));
}
