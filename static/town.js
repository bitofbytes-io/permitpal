// The town is an optional view. Forms and navigation initialize independently.
const stage = document.getElementById("town");
const cv = stage.querySelector("canvas");
const root = document.documentElement;
let failed = false;
function fail(error) {
  if (failed) return;
  failed = true;
  cv.hidden = true;
  document.getElementById("whole-town").hidden = true;
  document.getElementById("edit-skill").hidden = true;
  delete stage.dataset.ready;
  console.warn("Town unavailable", error);
}

import("./vendor/three-0.160.0.module.min.js").then(start).catch(fail);

function guarded(fn) {
  return (...args) => {
    if (failed) return;
    try {
      fn(...args);
    } catch (error) {
      fail(error);
    }
  };
}
function listen(target, type, fn, options) {
  target.addEventListener(type, guarded(fn), options);
}

function start(THREE) {
  listen(cv, "webglcontextlost", () => fail("WebGL context lost"));
  const V3 = THREE.Vector3;
  const rnd = (
    (s) => () =>
      (s = (s * 16807) % 2147483647) / 2147483647
  )(4242);
  if (
    !cv.getContext("webgl2", { alpha: true, antialias: true }) &&
    !cv.getContext("webgl", { alpha: true, antialias: true })
  ) {
    fail("WebGL unavailable");
    return;
  }
  const gl = new THREE.WebGLRenderer({ canvas: cv, antialias: true, alpha: true });
  gl.shadowMap.enabled = true;
  gl.shadowMap.type = THREE.PCFSoftShadowMap;
  const scene = new THREE.Scene(),
    cam = new THREE.OrthographicCamera(-1, 1, 1, -1, 1, 400);
  const hemi = new THREE.HemisphereLight(0xffffff, 0xffc46b, 1.7),
    sun = new THREE.DirectionalLight(0xfff2d6, 2.6);
  sun.castShadow = true;
  sun.shadow.mapSize.set(2048, 2048);
  Object.assign(sun.shadow.camera, { left: -58, right: 58, top: 58, bottom: -58, near: 10, far: 200 });
  sun.shadow.bias = -0.0006;
  sun.shadow.normalBias = 0.08;
  scene.add(hemi, sun, sun.target);

  // Merge simple shapes into one vertex-coloured geometry, so a house is one draw.
  const col = new THREE.Color();
  function merge(list) {
    const P = [],
      N = [],
      C = [];
    for (const [g0, c, x = 0, y = 0, z = 0, ry = 0] of list) {
      const g = g0.index ? g0.toNonIndexed() : g0.clone();
      if (ry) g.rotateY(ry);
      g.translate(x, y, z);
      P.push(...g.attributes.position.array);
      N.push(...g.attributes.normal.array);
      col.set(c);
      for (let i = 0; i < g.attributes.position.count; i++) C.push(col.r, col.g, col.b);
    }
    const m = new THREE.BufferGeometry();
    for (const [k, a] of [
      ["position", P],
      ["normal", N],
      ["color", C],
    ])
      m.setAttribute(k, new THREE.Float32BufferAttribute(a, 3));
    return m;
  }
  const box = (w, h, d) => new THREE.BoxGeometry(w, h, d),
    cyl = (a, b, h, n = 16) => new THREE.CylinderGeometry(a, b, h, n);
  const slab = (w, d, h, r) => {
    const s = new THREE.Shape(),
      a = w / 2,
      b = d / 2;
    s.moveTo(-a + r, -b);
    s.lineTo(a - r, -b);
    s.quadraticCurveTo(a, -b, a, -b + r);
    s.lineTo(a, b - r);
    s.quadraticCurveTo(a, b, a - r, b);
    s.lineTo(-a + r, b);
    s.quadraticCurveTo(-a, b, -a, b - r);
    s.lineTo(-a, -b + r);
    s.quadraticCurveTo(-a, -b, -a + r, -b);
    const g = new THREE.ExtrudeGeometry(s, { depth: h, bevelEnabled: false, curveSegments: 14 });
    g.rotateX(-Math.PI / 2);
    return g;
  };
  const prism = (w, h, d) => {
    const s = new THREE.Shape();
    s.moveTo(-w / 2, 0);
    s.lineTo(w / 2, 0);
    s.lineTo(0, h);
    s.closePath();
    const g = new THREE.ExtrudeGeometry(s, { depth: d, bevelEnabled: false });
    g.translate(0, 0, -d / 2);
    return g;
  };
  const paint = new THREE.MeshLambertMaterial({ vertexColors: true });
  const add = (geo, mat = paint, cast = true, to = scene) => {
    const m = new THREE.Mesh(geo, mat);
    m.castShadow = cast;
    m.receiveShadow = true;
    to.add(m);
    return m;
  };

  // Ground: a chunky board, slate roads and nine raised blocks.
  const node = (i) => -30 + 20 * i,
    ground = [
      [slab(76, 76, 4, 9), "#ff8a5c", 0, -4.35, 0],
      [slab(76, 76, 0.3, 9), "#8fd6a6", 0, -0.35, 0],
    ];
  for (let i = 0; i < 4; i++)
    ground.push([box(67, 0.1, 6.6), "#4b4669", 0, 0, node(i)], [box(6.6, 0.1, 67), "#4b4669", node(i), 0, 0]);
  for (let i = 0; i < 3; i++)
    for (let j = 0; j < 3; j++)
      ground.push([slab(13.4, 13.4, 0.35, 1.6), "#fff3d9", node(i) + 10, 0, node(j) + 10]);
  for (let i = 0; i < 4; i++)
    for (let j = 0; j < 4; j++) {
      for (let k = -2; k < 3; k++) {
        if (i < 3) ground.push([box(1.5, 0.06, 0.22), "#ffffff", node(i) + 10 + k * 2.7, 0.06, node(j)]);
        if (j < 3) ground.push([box(0.22, 0.06, 1.5), "#ffffff", node(i), 0.06, node(j) + 10 + k * 2.7]);
      }
    }
  add(merge(ground), paint, false);

  // Sixty lots over eight blocks. The middle block belongs to the DMV.
  const lots = [],
    parks = [],
    order = [
      [1, 0],
      [2, 0],
      [2, 1],
      [1, 2],
      [0, 1],
      [0, 0],
      [0, 2],
      [2, 2],
    ];
  order.forEach(([bi, bj], b) => {
    const cells = [];
    for (let r = 0; r < 3; r++)
      for (let c = 0; c < 3; c++) cells.push([node(bi) + 10 + (c - 1) * 4.35, node(bj) + 10 + (r - 1) * 4.35]);
    const skip = b % 2 ? [4, 8] : [4];
    cells.forEach((p, k) => (skip.includes(k) || lots.length === 60 ? parks : lots).push(p));
  });
  const plots = new THREE.InstancedMesh(
      box(3.3, 0.06, 3.3),
      new THREE.MeshLambertMaterial({ color: "#ecd3a4" }),
      60,
    ),
    mx = new THREE.Matrix4();
  plots.receiveShadow = true;
  lots.forEach(([x, z], i) => plots.setMatrixAt(i, mx.makeTranslation(x, 0.37, z)));
  scene.add(plots);
  const tree = (x, z, s, c) => [
    [cyl(0.16 * s, 0.2 * s, 1 * s, 6), "#8a5a44", x, 0.8 * s, z],
    [new THREE.IcosahedronGeometry(1.05 * s, 1), c, x, 2 * s, z],
    [new THREE.IcosahedronGeometry(0.7 * s, 1), c, x + 0.5 * s, 2.7 * s, z + 0.1],
  ];
  const greens = ["#1f9e74", "#2fb380", "#168a6b"],
    woods = [];
  parks.forEach(([x, z], i) => {
    woods.push(...tree(x - 0.6, z, 0.95, greens[i % 3]), ...tree(x + 1, z + 0.8, 0.7, greens[(i + 1) % 3]));
  });
  for (let i = 0; i < 26; i++) {
    const a = -34 + (i % 13) * 5.6,
      e = 35.6;
    woods.push(
      ...(i < 13 ? tree(a, -e, 0.8 + rnd() * 0.4, greens[i % 3]) : tree(-e, a, 0.8 + rnd() * 0.4, greens[i % 3])),
    );
  }
  add(merge(woods));

  const litM = new THREE.MeshBasicMaterial({ color: "#7fb6e8" }),
    dimM = new THREE.MeshBasicMaterial({ color: "#6f9fce" }),
    ghost = [
      new THREE.MeshLambertMaterial({ color: "#ffffff", transparent: true, opacity: 0.62 }),
      new THREE.MeshLambertMaterial({ color: "#7f8cff", transparent: true, opacity: 0.7 }),
    ];
  const walls = ["#ff6d57", "#ffffff", "#ffb3c1", "#26a69a", "#ffd15c", "#ffffff", "#f2734f"],
    nightWalls = ["#4456d6", "#5c6cf0", "#3a47b0"],
    roofs = ["#d63b2f", "#2b5c8a", "#7d3c98", "#20756d"];
  const houses = lots.map(([x, z], i) => {
    const r = rnd(),
      kind = [2, 3, 18, 33, 48].includes(i + 1) ? 4 : i % 5,
      w = 2.7 + rnd() * 0.5,
      d = 2.7 + rnd() * 0.4,
      tall = kind === 2 ? 5.2 + r * 2.6 : kind === 1 ? 3.6 + r * 1.4 : 2 + r * 0.9,
      roof = roofs[i % 4],
      geo = (c) => {
        const g = [[box(w, tall, d), c, 0, tall / 2, 0]];
        if (kind === 0 || kind === 3)
          g.push(
            [prism(w + 0.5, 1.3, d + 0.4), roof, 0, tall, 0],
            [box(0.45, 1.1, 0.45), "#fff3d9", 0.7, tall + 0.9, -0.5],
          );
        if (kind === 1)
          g.push(
            [box(w + 0.25, 0.3, d + 0.25), roof, 0, tall, 0],
            [box(1, 0.6, 0.9), "#e9ddc8", -0.4, tall + 0.4, 0.2],
          );
        if (kind === 2)
          g.push(
            [box(w - 0.8, 0.8, d - 0.8), c, 0, tall + 0.4, 0],
            [cyl(0.06, 0.06, 1.6, 5), "#2b2047", 0, tall + 1.4, 0],
            [new THREE.SphereGeometry(0.18, 8, 6), "#d63b2f", 0, tall + 2.2, 0],
          );
        if (kind === 4) g.push([cyl(0.05, 1.95, 1.7, 4), roof, 0, tall + 0.85, 0, Math.PI / 4]);
        if (kind === 3)
          for (let k = 0; k < 4; k++)
            g.push([
              box(w / 4, 0.14, 0.9),
              k % 2 ? "#ffffff" : roof,
              -w / 2 + w / 8 + (k * w) / 4,
              1.35,
              d / 2 + 0.4,
            ]);
        g.push([box(0.7, 1.1, 0.1), "#2b2047", -0.5, 0.55, d / 2 + 0.03]);
        return merge(g);
      };
    const on = [],
      off = [],
      rows = Math.max(1, Math.floor((tall - 0.9) / 1.15));
    for (let k = 0; k < rows; k++)
      for (let s = 0; s < 4; s++)
        for (const u of [-0.62, 0.62]) {
          if (!k && s === 0 && u < 0) continue;
          const y = 1.25 + k * 1.15;
          if (y > tall - 0.3) continue;
          const q = [
            box(0.55, 0.6, 0.08),
            "#fff",
            s === 0 ? u : s === 1 ? u : (s === 2 ? 1 : -1) * (w / 2 + 0.02),
            y,
            s === 0 ? d / 2 + 0.02 : s === 1 ? -d / 2 - 0.02 : u,
            s > 1 ? Math.PI / 2 : 0,
          ];
          (rnd() < 0.7 ? on : off).push(q);
        }
    const g = new THREE.Group();
    g.position.set(x, 0.38, z);
    const day = geo(walls[i % 7]),
      nite = geo(nightWalls[i % 3]),
      body = add(day, paint, true, g);
    if (on.length) add(merge(on), litM, false, g);
    if (off.length) add(merge(off), dimM, false, g);
    scene.add(g);
    // A draft extending a partial lot must leave its saved base solid.
    const preview = add(day, ghost[0], false);
    preview.position.copy(g.position);
    return { g, body, day, nite, preview, now: 0, to: 0 };
  });

  // DMV, in the middle of everything.
  const dmv = [
    [box(10.4, 3.4, 6), "#ffffff", 0, 2.05, -1.2],
    [box(11, 0.5, 6.6), "#0f7a4c", 0, 3.9, -1.2],
    [box(4.6, 4.8, 1), "#0f7a4c", 0, 2.7, 2],
    [box(3, 2.2, 0.3), "#bfe3ff", 0, 1.45, 2.5],
    [cyl(0.09, 0.09, 8, 6), "#d9d0ea", 4.6, 4.3, 3.8],
    [box(2.4, 1.4, 0.08), "#e5341f", 3.4, 7.5, 3.8],
  ];
  for (let i = 0; i < 4; i++) dmv.push([box(1.1, 1.3, 0.1), "#7fb6e8", [-4.2, -2.9, 2.9, 4.2][i], 2.2, 1.84]);
  dmv.push(...tree(-5, 4.6, 0.8, greens[0]), ...tree(5.2, 5, 0.7, greens[1]));
  add(merge(dmv)).position.y = 0.3;

  sun.position.set(Math.cos(-0.7) * 60, 75, Math.sin(-0.7) * 60 + 30);
  // Ten street lamps, one per night hour.
  const glowT = (() => {
    const c = document.createElement("canvas");
    c.width = c.height = 64;
    const x = c.getContext("2d"),
      g = x.createRadialGradient(32, 32, 0, 32, 32, 32);
    g.addColorStop(0, "rgba(255,214,130,.95)");
    g.addColorStop(0.5, "rgba(255,170,90,.35)");
    g.addColorStop(1, "rgba(255,150,90,0)");
    x.fillStyle = g;
    x.fillRect(0, 0, 64, 64);
    return new THREE.CanvasTexture(c);
  })();
  const glowM = new THREE.MeshBasicMaterial({
    map: glowT,
    transparent: true,
    opacity: 0,
    depthWrite: false,
    blending: THREE.AdditiveBlending,
  });
  const poleG = merge([
    [cyl(0.12, 0.18, 4.6, 7), "#2b2047", 0, 2.3, 0],
    [box(1.5, 0.16, 0.16), "#2b2047", 0.6, 4.6, 0],
  ]);
  const lamps = [
    [-6.2, 6.2],
    [6.2, 6.2],
    [6.2, -6.2],
    [-3, -6.4],
    [13.8, 13.8],
    [-13.8, 13.8],
    [13.8, -13.8],
    [-13.8, -13.8],
    [26.2, 6],
    [6, 26.2],
  ].map(([x, z], i) => {
    const g = new THREE.Group();
    g.position.set(x, 0.3, z);
    g.rotation.y = [-0.8, 0.8, 2.3, -2.3][i % 4];
    add(poleG, paint, true, g);
    const bulb = add(
      new THREE.SphereGeometry(0.42, 12, 8),
      new THREE.MeshBasicMaterial({ color: "#cfc8de" }),
      false,
      g,
    );
    bulb.position.set(1.3, 4.4, 0);
    const pool = new THREE.Mesh(new THREE.PlaneGeometry(15, 15), glowM);
    pool.rotation.x = -Math.PI / 2;
    pool.position.set(1.3, 0.18, 0);
    g.add(pool);
    scene.add(g);
    return { bulb, pool, lit: 0 };
  });

  // Cars. A path is keyframes of [seconds, forward, right, heading°, brake], eased without overshoot.
  const carShape = (() => {
    const s = new THREE.Shape();
    [
      [-1.55, 0.3],
      [1.55, 0.3],
      [1.62, 0.85],
      [0.75, 1],
      [-1.6, 1.02],
    ].forEach((p, i) => (i ? s.lineTo(...p) : s.moveTo(...p)));
    const g = new THREE.ExtrudeGeometry(s, {
      depth: 1.2,
      bevelSize: 0.12,
      bevelThickness: 0.12,
      bevelSegments: 2,
    });
    g.translate(0, 0, -0.6);
    return g;
  })();
  const cabShape = (() => {
    const s = new THREE.Shape();
    [
      [-1.25, 1],
      [0.7, 1],
      [0.25, 1.62],
      [-0.95, 1.62],
    ].forEach((p, i) => (i ? s.lineTo(...p) : s.moveTo(...p)));
    const g = new THREE.ExtrudeGeometry(s, { depth: 1, bevelSize: 0.07, bevelThickness: 0.07, bevelSegments: 1 });
    g.translate(0, 0, -0.5);
    return g;
  })();
  const trim = merge([
    ...[
      [-1, 0.72],
      [1, 0.72],
      [-1, -0.72],
      [1, -0.72],
    ].map(([x, z]) => {
      const w = cyl(0.34, 0.34, 0.26, 14);
      w.rotateX(Math.PI / 2);
      return [w, "#231a3d", x, 0.34, z];
    }),
    [box(1.15, 0.1, 0.92), "#ffffff", -0.35, 1.7, 0],
    [box(0.1, 0.2, 0.34), "#fff6c9", 1.72, 0.72, 0.4],
    [box(0.1, 0.2, 0.34), "#fff6c9", 1.72, 0.72, -0.4],
  ]);
  const glass = new THREE.MeshLambertMaterial({ color: "#3b3560" }),
    tint = { good: "#0fb3a2", fair: "#ffb81c", bad: "#f0382a", "": "#ffffff" };
  const beamG = new THREE.CircleGeometry(6, 14, -0.34, 0.68);
  beamG.rotateX(-Math.PI / 2);
  const beamM = new THREE.MeshBasicMaterial({
    color: "#ffe9a8",
    transparent: true,
    opacity: 0,
    depthWrite: false,
    blending: THREE.AdditiveBlending,
  });
  // Each pair shares geometry and switches together, saving three draws per car.
  const tailLights = merge([0.45, -0.45].map((z) => [box(0.08, 0.2, 0.34), "#fff", -1.74, 0.76, z]));
  const indicators = merge([-1.72, 1.7].map((x) => [box(0.12, 0.16, 0.16), "#fff", x, 0.76, 0]));
  function car(color) {
    const g = new THREE.Group(),
      paintM = new THREE.MeshLambertMaterial({ color }),
      stopM = new THREE.MeshBasicMaterial({ color: "#7a1f2b" }),
      l = new THREE.MeshBasicMaterial({ color: "#c98a2b" }),
      r = l.clone();
    add(carShape, paintM, true, g);
    add(cabShape, glass, true, g);
    add(trim, paint, false, g);
    add(tailLights, stopM, false, g);
    add(indicators, r, false, g).position.z = 0.7;
    add(indicators, l, false, g).position.z = -0.7;
    const b = new THREE.Mesh(beamG, beamM);
    b.position.set(1.6, 0.14, 0);
    g.add(b);
    return {
      g,
      paintM,
      stop: (on) => stopM.color.set(on ? "#ff2a1a" : "#7a1f2b"),
      sig: (a, on) => {
        l.color.set(a < 0 && on ? "#ffd23d" : "#a8742a");
        r.color.set(a > 0 && on ? "#ffd23d" : "#a8742a");
      },
    };
  }
  function sample(K, t) {
    let i = 0;
    while (i < K.length - 2 && t > K[i + 1][0]) i++;
    const a = K[i],
      b = K[i + 1],
      dt = b[0] - a[0],
      u = Math.min(1, Math.max(0, (t - a[0]) / dt)),
      out = [];
    const slope = (k, c) => {
      if (k <= 0 || k >= K.length - 1)
        return k <= 0
          ? (K[1][c] - K[0][c]) / (K[1][0] - K[0][0])
          : (K[k][c] - K[k - 1][c]) / (K[k][0] - K[k - 1][0]);
      const p = (K[k][c] - K[k - 1][c]) / (K[k][0] - K[k - 1][0]),
        q = (K[k + 1][c] - K[k][c]) / (K[k + 1][0] - K[k][0]);
      return p * q <= 0 ? 0 : (2 * p * q) / (p + q);
    };
    for (const c of [1, 2, 3]) {
      const m0 = slope(i, c) * dt,
        m1 = slope(i + 1, c) * dt;
      out.push(
        (2 * u ** 3 - 3 * u * u + 1) * a[c] +
          (u ** 3 - 2 * u * u + u) * m0 +
          (3 * u * u - 2 * u ** 3) * b[c] +
          (u ** 3 - u * u) * m1,
      );
    }
    return out;
  }
  const arc = (t0, t1, cx, cz, r, a0, a1, h0, h1) =>
    Array.from({ length: 5 }, (_, i) => {
      const u = i / 4,
        a = a0 + (a1 - a0) * u;
      return [t0 + (t1 - t0) * u, cx + r * Math.cos(a), cz + r * Math.sin(a), h0 + (h1 - h0) * u];
    });
  const L = 1.6,
    hill = (x) => (Math.abs(x) < 7 ? (2.3 * (1 + Math.cos((Math.PI * x) / 7))) / 2 : 0);
  // kind h: along x from node (i,j). kind v: along z. n: centred on the crossing.
  const ACTS = {
    "quick-stop": [
      "h",
      0,
      0,
      [
        [0, -6.5, L, 0],
        [1.3, -0.5, L, 0],
        [1.75, 1.2, L, 0],
        [3.6, 1.2, L, 0],
        [5.4, 6.8, L, 0],
      ],
      [1.2, 3.6],
    ],
    "turn-about": [
      "h",
      2,
      3,
      [
        [0, -6, L, 0],
        [1.4, -1.6, L, 0],
        [3, 1.3, -1.5, 65],
        [3.6, 1.3, -1.5, 65],
        [5, 0.5, 1.2, 115],
        [5.6, 0.5, 1.2, 115],
        [7, -2.2, -L, 180],
        [8.4, -6.8, -L, 180],
      ],
      [2.8, 3.7],
      -1,
    ],
    "stop-on-grade": [
      "v",
      3,
      1,
      [
        [0, -5.4, L, 0],
        [2.2, -3.3, L, 0],
        [5.2, -3.3, L, 0],
        [7.2, 7, L, 0],
      ],
      [1.4, 5.2],
    ],
    "start-on-grade": [
      "v",
      0,
      1,
      [
        [0, -3.6, L, 0],
        [2, -3.6, L, 0],
        [2.5, -3.6, L, 0],
        [5.4, 7, L, 0],
      ],
      [0, 2.1],
    ],
    backing: [
      "h",
      2,
      0,
      [
        [0, -5.5, L, 0],
        [1.8, 4.6, L, 0],
        [2.8, 4.6, L, 0],
        [6.6, -5.5, L, 0],
      ],
      [1.6, 2.8],
    ],
    "approach-corner": [
      "h",
      0,
      3,
      [
        [0, -6.8, L, 0],
        [2, 0.5, L, 0],
        [4.2, 4.6, L, 0],
        [6, 4.6, L, 0],
      ],
      [2, 6],
      1,
    ],
    "right-turns": [
      "n",
      1,
      2,
      [
        [0, -13, L, 0],
        [1.9, -5.2, L, 0],
        ...arc(2.4, 4, -L - 2.2, L + 2.2, 2.2, -Math.PI / 2, 0, 0, -90),
        [6, -L, 13, -90],
      ],
      [1.3, 2.6],
      1,
    ],
    "left-turns": [
      "n",
      3,
      1,
      [
        [0, -13, L, 0],
        [1.8, -4.4, L, 0],
        [2.8, -4.2, L, 0],
        ...arc(3.4, 5.2, -2.6, -2.6, 4.2, Math.PI / 2, 0, 0, 90),
        [7, L, -13, 90],
      ],
      [1.4, 3],
      -1,
    ],
    "traffic-lights": [
      "n",
      1,
      1,
      [
        [0, -13, L, 0],
        [2, -5.4, L, 0],
        [4.4, -5.4, L, 0],
        [7, 13, L, 0],
      ],
      [1.3, 4.4],
    ],
    "use-of-controls": [
      "v",
      1,
      0,
      [
        [0, -6.5, L, 0],
        [6, 6.5, L, 0],
      ],
      [9, 9],
      2,
    ],
    starts: [
      "h",
      1,
      0,
      [
        [0, -4.5, 2.5, 0],
        [1.6, -4.5, 2.5, 0],
        [3.2, -0.5, L, 0],
        [4.8, 6.8, L, 0],
      ],
      [0, 1.6],
      -1,
    ],
    "use-of-lane": [
      "h",
      1,
      3,
      [
        [0, -6.8, L, 0],
        [1.3, -3, L, 0],
        [2, 0, 0, 14],
        [2.8, 3, -L, 0],
        [4, 6.8, -L, 0],
      ],
      [9, 9],
      -1,
    ],
    "use-of-brake": [
      "v",
      2,
      0,
      [
        [0, -6.8, L, 0],
        [1.4, -0.6, L, 0],
        [2.6, 2.6, L, 0],
        [4, 4, L, 0],
        [5.6, 4, L, 0],
      ],
      [1.2, 6],
    ],
    following: [
      "v",
      0,
      2,
      [
        [0, -7, L, 0],
        [5.4, 3, L, 0],
      ],
      [9, 9],
    ],
    attention: [
      "v",
      2,
      2,
      [
        [0, -7, L, 0],
        [1.8, -2.4, L, 0],
        [5, -2.4, L, 0],
        [7, 7, L, 0],
      ],
      [1.2, 5],
    ],
    "stop-signs": [
      "n",
      2,
      2,
      [
        [0, -13, L, 0],
        [2.2, -5, L, 0],
        [4.2, -5, L, 0],
        [6.8, 13, L, 0],
      ],
      [1.4, 4.2],
    ],
    parking: [
      "v",
      3,
      2,
      [
        [0, -6.5, L, 0],
        [1.8, 3.4, 1.1, 0],
        [2.6, 3.4, 1.1, 0],
        [3.9, 1.3, 1.9, 32],
        [5.2, -0.2, 2.55, 0],
        [7.6, -0.2, 2.55, 0],
      ],
      [1.6, 2.6],
      1,
    ],
  };
  // Reuse the closest scene for the original checklist. Keep the stored key
  // for ratings, labels, bookmarks and edits, even when the scene differs.
  const legacyScenes = new Map([
    ["starting-the-car", "starts"],
    ["posture", "use-of-controls"],
    ["forward-movement", "following"],
    ["yield-caution-lights", "use-of-brake"],
    ["lane-changes", "use-of-lane"],
    ["turn-lanes", "right-turns"],
    ["left-right-turns", "left-turns"],
    ["three-point-turn", "turn-about"],
    ["driver-courtesy", "attention"],
  ]);
  const readState = (node) => JSON.parse(node.getAttribute("data-town"));
  const initialState = document.getElementById("town-state");
  // A skill without a scene is still editable in the checklist.
  const scenes = readState(initialState).skills
    .map(({ key, title }) => ({ key, title, sceneKey: legacyScenes.get(key) ?? key }))
    .filter(({ sceneKey }) => Object.hasOwn(ACTS, sceneKey));
  const picks = [],
    cars = scenes.map(({ key, title, sceneKey }, n) => {
      const [kind, i, j, K, brake, turn = 0] = ACTS[sceneKey],
        g = new THREE.Group(),
        c = car("#fff");
      g.position.set(node(i) + (kind === "h" ? 10 : 0), 0.06, node(j) + (kind === "v" ? 10 : 0));
      if (kind === "v") g.rotation.y = -Math.PI / 2;
      g.add(c.g);
      scene.add(g);
      const o = {
        key,
        title,
        K,
        brake,
        turn,
        c,
        g,
        kind,
        T: K[K.length - 1][0] + 0.5,
        phase: rnd() * 6,
        onHill: sceneKey.endsWith("grade"),
        at: new V3(),
      };
      const pick = new THREE.Mesh(box(5, 4, 3.6), new THREE.MeshBasicMaterial({ visible: false }));
      pick.position.y = 1;
      pick.userData = o;
      c.g.add(pick);
      picks.push(pick);
      const prop = (list, x = 0, z = 0) => {
        const m = add(merge(list), paint, true, g);
        m.position.set(x, 0, z);
        return m;
      };
      if (o.onHill) {
        const G = [],
          n = 24;
        for (let k = 0; k < n; k++) {
          const a = -7 + (14 * k) / n,
            b = a + 14 / n,
            y = (hill(a) + hill(b)) / 2;
          const s = box(Math.hypot(b - a, hill(b) - hill(a)) + 0.04, 0.16, 6.6);
          s.rotateZ(Math.atan2(hill(b) - hill(a), b - a));
          G.push(
            [s, "#4b4669", (a + b) / 2, y, 0],
            [
              box(b - a, Math.max(0.02, y - 0.1), 6.5),
              "#ff8a5c",
              (a + b) / 2,
              Math.max(0.02, y - 0.1) / 2 - 0.04,
              0,
            ],
          );
          if (k % 5 < 2) {
            const d = box(b - a, 0.06, 0.22);
            d.rotateZ(Math.atan2(hill(b) - hill(a), b - a));
            G.push([d, "#fff", (a + b) / 2, y + 0.11, 0]);
          }
        }
        prop(G);
      }
      if (sceneKey === "stop-signs") {
        const s = cyl(0.75, 0.75, 0.14, 8);
        s.rotateZ(Math.PI / 2);
        s.rotateX(Math.PI / 8);
        prop(
          [
            [cyl(0.08, 0.08, 3, 6), "#d9d0ea", 0, 1.5, 0],
            [s, "#e5341f", -0.1, 3, 0],
            [box(0.05, 0.22, 0.9), "#fff", -0.2, 3, 0],
          ],
          -4,
          4.2,
        );
        prop([[box(0.45, 0.06, 2.9), "#fff", -3.4, 0.08, L]]);
      }
      if (sceneKey === "traffic-lights") {
        prop(
          [
            [cyl(0.12, 0.14, 5.2, 7), "#2b2047", 0, 2.6, 4.2],
            [box(0.14, 0.14, 3), "#2b2047", 0, 5.2, 2.9],
            [box(0.7, 2.1, 0.8), "#2b2047", 0, 4.6, L],
          ],
          3.6,
        );
        o.bulbs = ["#ff3b2a", "#ffc53d", "#35e07f"].map((k, q) => {
          const m = add(
            new THREE.SphereGeometry(0.27, 10, 8),
            new THREE.MeshBasicMaterial({ color: k }),
            false,
            g,
          );
          m.position.set(3.2, 5.25 - q * 0.64, L);
          m.userData.on = k;
          return m;
        });
        prop([[box(0.45, 0.06, 2.9), "#fff", -3.6, 0.08, L]]);
      }
      if (sceneKey === "attention") {
        prop(Array.from({ length: 6 }, (_, q) => [box(2, 0.06, 0.55), "#fff", 0.6, 0.08, -2.75 + q * 1.1]));
        o.walker = prop(
          [
            [cyl(0.26, 0.4, 1.1, 8), "#e5341f", 0, 0.8, 0],
            [new THREE.SphereGeometry(0.32, 10, 8), "#ffd9b8", 0, 1.65, 0],
          ],
          0.6,
        );
      }
      if (sceneKey === "following") {
        o.lead = car("#ffb3c1");
        g.add(o.lead.g);
      }
      if (sceneKey === "parking")
        for (const x of [3.9, -4.5]) {
          const p = car(x > 0 ? "#ffb3c1" : "#d9d0ea");
          p.g.position.set(x, 0, 2.55);
          g.add(p.g);
        }
      if (sceneKey === "backing")
        prop([
          [cyl(0.05, 0.3, 0.8, 8), "#ff7a1a", -6.6, 0.4, 2.9],
          [cyl(0.05, 0.3, 0.8, 8), "#ff7a1a", -6.6, 0.4, 0.3],
        ]);
      if (sceneKey === "use-of-lane") prop([[box(12, 0.06, 0.22), "#ffd15c", 0, 0.06, -3.05]]);
      o.ring = add(
        new THREE.RingGeometry(2.1, 2.6, 28),
        new THREE.MeshBasicMaterial({ color: "#ff3d28", side: 2 }),
        false,
        c.g,
      );
      o.ring.rotation.x = -Math.PI / 2;
      o.ring.position.y = 0.13;
      o.ring.visible = false;
      if (n % 2) o.phase += 2;
      return o;
    });
  function drive(o, time) {
    const demonstrating = o === sel && demoStart !== null && time >= demoStart;
    const t = still.matches ? o.T * 0.42 : demonstrating ? time - demoStart : (time + o.phase) % o.T;
    const r = demonstrating ? "good" : o.rating,
      wob = r === "bad" ? 1 : r === "fair" ? 0.28 : 0;
    // An unrated skill has not been driven yet, so its car waits at the start.
    let [x, z, a] = sample(o.K, r ? Math.min(t, o.T - 0.5) : 0);
    if (r) {
      // Keep a waiting car clear of the kerb while preserving the hill rollback.
      const i = o.K.findIndex((point) => point[0] > t);
      const parked = i < 1 || o.K[i].slice(1, 4).every((v, j) => v === o.K[i - 1][j + 1]);
      const weave = parked ? 0 : wob;
      z += weave * (Math.sin(t * 3.1) * 0.34 + Math.sin(t * 7.3) * 0.12);
      a += weave * Math.cos(t * 3.1) * 9;
      if (o.key === "start-on-grade" && wob === 1)
        x -= wob * 2.2 * Math.max(0, Math.sin(Math.min(1, t / 2.6) * Math.PI));
      if (weave === 1 && t < o.T - 1) x += Math.max(-0.4, Math.sin(t * 5) * 0.28);
    }
    const g = o.c.g;
    g.position.set(x, 0, z);
    g.rotation.set(0, (a * Math.PI) / 180, 0);
    if (o.onHill) {
      g.position.y = hill(x) + 0.1;
      g.rotation.z = Math.atan2(hill(x + 0.3) - hill(x - 0.3), 0.6);
    }
    const s = r && !still.matches ? Math.min(1, demonstrating ? 1 : t / 0.3, (o.T - t) / 0.3) : 1;
    g.scale.setScalar(Math.max(0.001, s) * (o.on ? 1.12 : 1));
    const br = r && t > o.brake[0] && t < o.brake[1],
      blink = Math.sin(time * 9) > 0;
    o.c.stop(br);
    o.c.sig(o.turn === 2 ? (t < 3 ? -1 : 1) : o.turn, r && blink);
    if (o.bulbs) {
      const k = t < 4.2 ? 0 : t < 6.6 ? 2 : 1;
      o.bulbs.forEach((b, q) => b.material.color.set(q === k ? b.userData.on : "#4b4669"));
    }
    if (o.walker) o.walker.position.z = 3.9 - 7.8 * Math.min(1, Math.max(0, (t - 1.6) / 3.1));
    if (o.lead) {
      const [lx] = sample(o.K, r ? Math.min(t, 5.4) : 0);
      o.lead.g.position.set(lx + (r === "bad" ? 3.8 : 5), 0, L);
      o.lead.g.scale.setScalar(Math.max(0.001, s));
    }
  }

  let clock = 0;
  const focusZoom = 2.6;
  const view = { az: 0.78, azTo: 0.78, el: 0.76, x: 0, z: 0, tx: 0, tz: 0, zoom: 1, zTo: 1 };
  let W, H;
  let titleRight = 0, titleBottom = 0;
  function measureTitle() {
    const title = document.getElementById("town-head");
    titleRight = title.offsetLeft + title.offsetWidth;
    titleBottom = title.offsetTop + title.offsetHeight;
    requestDraw();
  }
  const titleObserver = new ResizeObserver(guarded(measureTitle));
  let lowResolution = false;
  function size() {
    W = stage.clientWidth;
    H = stage.clientHeight;
    gl.setPixelRatio(lowResolution ? 1 : Math.min(devicePixelRatio, W < 900 ? 1.6 : 2));
    gl.setSize(W, H, false);
    requestDraw();
  }
  function frameCam() {
    const wide = innerWidth >= 900;
    // In short landscape views the title sits beside the board. In portrait
    // use the sky above the board first, reserving more room as text wraps.
    const beside = !wide && titleRight < W / 2;
    const overview = clamp((focusZoom - view.zoom) / (focusZoom - 1));
    const side = wide ? 420 : beside ? -titleRight * overview : 0;
    const clearance = (H - W * 0.72) / 2; // projected board when fitted to width
    const reserve = Math.min(titleBottom, 2 * (titleBottom + 12 - clearance));
    const head = wide || beside ? 0 : 60 + Math.max(0, reserve - 60) * overview;
    const u = Math.max(107 / (W - Math.abs(side)), 92 / (H - head)) / view.zoom;
    cam.left = ((-W + side) / 2) * u;
    cam.right = ((W + side) / 2) * u;
    cam.top = ((H + head) / 2) * u;
    cam.bottom = ((-H + head) / 2) * u;
    cam.updateProjectionMatrix();
    cam.position.set(
      view.x + Math.sin(view.az) * Math.cos(view.el) * 150,
      Math.sin(view.el) * 150,
      view.z + Math.cos(view.az) * Math.cos(view.el) * 150,
    );
    cam.lookAt(view.x, 0, view.z);
    cam.updateMatrixWorld();
  }

  const still = matchMedia("(prefers-reduced-motion: reduce)");
  const clamp = (value) => Math.min(1, Math.max(0, value));
  const c1 = new THREE.Color(),
    mixc = (a, b, n) => c1.set(a).lerp(col.set(b), n);
  let stateNode,
    state,
    ripple = -1,
    prev = 0;
  const form = document.getElementById("drive-form");
  let draft = {
    day: Number(form.elements.add_day.dataset.minutes || 0),
    night: Number(form.elements.add_night.dataset.minutes || 0),
  };

  function plan() {
    const start = Math.min(3600, state.credited);
    const pending = Math.min(state.weekLeft, draft.day + draft.night, 3600 - start);
    const end = start + pending;
    const nightStart = end - Math.min(pending, draft.night);
    stage.dataset.ghosts = pending;
    houses.forEach(({ preview }, i) => {
      const lo = i * 60;
      const height = clamp((end - lo) / 60);
      preview.visible = height > clamp((start - lo) / 60);
      preview.material = ghost[Number(lo + 60 > nightStart && end > nightStart)];
      preview.scale.set(Math.min(1, 0.4 + height), height, Math.min(1, 0.4 + height));
    });
    requestDraw();
  }

  function sync() {
    const next = document.getElementById("town-state");
    if (!next || next === stateNode) return;
    const initial = !stateNode;
    stateNode = next;
    titleObserver.disconnect();
    titleObserver.observe(document.getElementById("town-head"));
    state = readState(next);
    houses.forEach((b, i) => {
      b.to = clamp((state.credited - i * 60) / 60);
      if (initial) b.now = b.to;
      b.body.geometry = state.houses[i] === "n" ? b.nite : b.day;
    });
    lamps.forEach((lamp, i) => (lamp.lit = clamp((state.night - i * 60) / 60)));
    const ratings = new Map(state.skills.map(({ key, rating }) => [key, rating]));
    cars.forEach((o) => {
      const rating = ratings.get(o.key) ?? "not_rated";
      o.rating = rating === "not_rated" ? "" : rating;
      o.c.paintM.color.set(tint[o.rating]);
    });
    focusKeys = state.focus;
    tag("test", state.test, "test");
    if (sel) document.getElementById("requirement-" + sel.key)?.classList.add("selected");
    if (state.celebrate && !still.matches) ripple = 0;
    plan();
  }
  listen(document, "permitpal:draft", (e) => {
    draft = e.detail;
    plan();
  });
  listen(document, "htmx:afterSettle", sync);
  listen(still, "change", resume);

  function updateLots(dt, k) {
    let moving = false,
      drawn = 0;
    if (still.matches) ripple = -1;
    if (ripple >= 0) {
      ripple += dt * 26;
      if (ripple > 90) ripple = -1;
    }
    houses.forEach((b, i) => {
      b.now += (b.to - b.now) * k;
      if (Math.abs(b.to - b.now) < 0.002) b.now = b.to;
      drawn += b.now * 60;
      moving ||= b.now !== b.to;
      const spring = b.to > b.now && !still.matches ? 1 + 0.18 * Math.sin((1 - (b.to - b.now)) * Math.PI) : 1,
        d = Math.hypot(...lots[i]),
        hop = ripple >= 0 ? Math.max(0, 1 - Math.abs(ripple - d) / 7) * 2.2 : 0;
      b.g.visible = b.now > 0.01;
      b.g.scale.set(Math.min(1, 0.4 + b.now), Math.max(0.01, b.now * spring), Math.min(1, 0.4 + b.now));
      b.g.position.y = 0.38 + hop;
    });
    lamps.forEach((l) => {
      l.bulb.material.color.copy(mixc("#cfc8de", "#ffd98a", l.lit));
      l.pool.visible = l.lit > 0;
      l.pool.scale.setScalar(0.4 + 0.6 * l.lit);
    });

    const value = String(Math.round(drawn));
    if (stage.dataset.houses !== value) stage.dataset.houses = value;
    if (moving || ripple >= 0) requestDraw();
  }

  let sel = null,
    down = null,
    demoStart = null;
  const home = document.getElementById("whole-town");
  const edit = document.getElementById("edit-skill");
  const skillKey = () => location.hash.match(/^#requirement-(.+)$/)?.[1] || "";
  function selectSkill(key) {
    sel = cars.find((o) => o.key === key) || null;
    for (const o of cars) {
      o.on = o === sel;
      o.ring.visible = o.on;
    }
    stage.dataset.selected = sel?.key || "";
    home.hidden = edit.hidden = !sel;
    document.querySelector(".checklist-row.selected")?.classList.remove("selected");
    if (sel) {
      edit.href = "#requirement-" + sel.key;
      edit.textContent = "Edit " + sel.title;
      document.getElementById("requirement-" + sel.key)?.classList.add("selected");
      document.dispatchEvent(new Event("permitpal:selection"));
    }
    view.zTo = sel ? focusZoom : 1;
    view.tx = sel?.g.position.x || 0;
    view.tz = sel?.g.position.z || 0;
    if (!sel) view.azTo = 0.78;
    demoStart = sel && !sel.rating && !still.matches ? Infinity : null;
    requestDraw();
  }

  function reset() {
    history.replaceState(null, "", location.pathname + location.search);
    selectSkill("");
  }
  listen(home, "click", reset);
  listen(document, "keydown", (e) => {
    if (e.key === "Escape" && sel && !document.querySelector("dialog[open]")) reset();
  });
  listen(window, "hashchange", () => selectSkill(skillKey()));
  listen(document, "permitpal:replay", () => selectSkill(skillKey()));
  function choose(key) {
    const hash = "#requirement-" + key;
    if (innerWidth < 900) {
      history.replaceState(null, "", hash);
      selectSkill(key);
    } else {
      if (location.hash !== hash) location.hash = hash;
      else selectSkill(key);
      document.getElementById(hash.slice(1))?.scrollIntoView();
    }
  }

  listen(cv, "pointerdown", (e) => {
    if (!e.isPrimary || e.button !== 0) return;
    down = { x: e.clientX, y: e.clientY, az: view.azTo, moved: 0 };
    cv.setPointerCapture(e.pointerId);
  });
  listen(cv, "pointermove", (e) => {
    if (!e.isPrimary) return;
    if (!down) {
      cv.classList.toggle("car", !!hit(e));
      return;
    }
    const dx = e.clientX - down.x,
      dy = e.clientY - down.y;
    down.moved = Math.max(down.moved, Math.hypot(dx, dy));
    if (down.moved > 6 && Math.abs(dx) > Math.abs(dy)) {
      view.azTo = down.az - dx * 0.006;
      requestDraw();
    }
  });
  listen(cv, "pointerup", (e) => {
    if (!e.isPrimary || !down) return;
    if (down.moved <= 6 && Math.hypot(e.clientX - down.x, e.clientY - down.y) <= 6) {
      const car = hit(e);
      if (car) choose(car.key);
    }
    down = null;
  });
  listen(cv, "pointercancel", () => (down = null));
  listen(
    cv,
    "wheel",
    (e) => {
      if (innerWidth < 900) return;
      e.preventDefault();
      view.zTo = Math.min(4, Math.max(0.8, view.zTo * Math.exp(-e.deltaY * 0.0012)));
      requestDraw();
    },
    { passive: false },
  );
  const ray = new THREE.Raycaster();
  function hit(e) {
    const r = cv.getBoundingClientRect();
    ray.setFromCamera(
      { x: ((e.clientX - r.left) / r.width) * 2 - 1, y: 1 - ((e.clientY - r.top) / r.height) * 2 },
      cam,
    );
    return ray.intersectObjects(picks)[0]?.object.userData;
  }
  // Name tags over the test centre, the practice list and the chosen car.
  const tags = new Map();
  function tag(id, text, cls = "") {
    let t = tags.get(id);
    if (!t) {
      t = document.createElement("div");
      document.getElementById("tags").append(t);
      tags.set(id, t);
    }
    const name = "tag " + cls;
    if (t.className !== name) t.className = name;
    if (t.textContent !== text) {
      t.textContent = text;
      t.w = 0;
    }
    return t;
  }
  const p3 = new V3();
  let focusKeys = [];
  // On a narrow stage or a rotated board two labels may share a corner.
  // Leave a gap for the pointer and keep the road-test label anchored.
  const placed = [];
  function put(t, x, y, z) {
    p3.set(x, y, z).project(cam);
    t.w ||= t.offsetWidth;
    const px = Math.min(W - t.w - 8, Math.max(8, ((p3.x + 1) / 2) * W - t.w / 2));
    let py = ((1 - p3.y) / 2) * H - 40;
    for (let i = 0; i < placed.length; i++) {
      const overlap = placed.find((b) => Math.abs(py - b.y) < 38 && px < b.right + 6 && px + t.w > b.left - 6);
      if (!overlap) break;
      py = overlap.y - 38;
    }
    // Leave out a displaced tag if it would cover the title or be clipped.
    // Keep its width measurable and always show the driver's selection.
    const overTitle = !sel && px < titleRight + 8 && py < titleBottom + 8;
    const hide = W < 900 && !t.classList.contains("hot") && (overTitle || py < 8 || py > H - 42);
    t.style.visibility = hide ? "hidden" : "";
    if (hide) return;
    placed.push({ left: px, right: px + t.w, y: py });
    t.style.transform = `translate(${px}px,${py}px)`;
  }
  function placeTags() {
    placed.length = 0;
    put(tags.get("test"), 0, 7.4, 1);
    for (const o of cars) {
      const show = o === sel || (!sel && W >= 600 && focusKeys.includes(o.key)),
        t = tags.get(o.key);
      if (!show) {
        if (t) t.hidden = true;
        continue;
      }
      const n = tag(o.key, o.title, o === sel ? "hot" : "");
      n.hidden = false;
      if (o === sel) o.c.g.getWorldPosition(o.at);
      else o.at.copy(o.g.position);
      put(n, o.at.x, 3.6 + (o.onHill ? 2 : 0), o.at.z);
    }
  }

  function moveCamera(k) {
    const ease = still.matches ? 1 : k * 0.8;
    view.x += (view.tx - view.x) * ease;
    view.z += (view.tz - view.z) * ease;
    view.zoom += (view.zTo - view.zoom) * ease;
    view.az += (view.azTo - view.az) * k;
    if (still.matches || sel?.rating) demoStart = null;
    if (
      demoStart === Infinity &&
      Math.hypot(view.tx - view.x, view.tz - view.z) < 0.7 &&
      Math.abs(view.zTo - view.zoom) < 0.06
    )
      demoStart = clock;
    if (demoStart !== null && clock - demoStart >= sel.T) demoStart = null;
    const demo = Number.isFinite(demoStart) ? sel.key : "";
    if (stage.dataset.demo !== demo) stage.dataset.demo = demo;
  }

  const skyValue = () => Number(root.dataset.sky === "night");
  let night = skyValue(),
    lastN = -1;
  listen(document, "permitpal:sky", requestDraw);
  function light(k) {
    const nightTo = skyValue();
    night += (nightTo - night) * (still.matches ? 1 : k * 0.6);
    if (Math.abs(nightTo - night) < 0.002) night = nightTo;
    if (night !== lastN) {
      lastN = night;
      const n = night;
      sun.color.copy(mixc("#fff2d6", "#8f8bff", n));
      sun.intensity = 2.6 - 1.7 * n;
      hemi.color.copy(mixc("#ffffff", "#7d78e0", n));
      hemi.groundColor.copy(mixc("#ffc46b", "#3a2a78", n));
      hemi.intensity = 1.7 - 0.75 * n;
      const a = -0.7 + n * 1.9;
      sun.position.set(Math.cos(a) * 60, 75, Math.sin(a) * 60 + 30);
      litM.color.copy(mixc("#8cc4ee", "#ffdc7a", n));
      dimM.color.copy(mixc("#7fb6e0", "#2c2560", n));
      glowM.opacity = n * 0.8;
      beamM.opacity = n * 0.26;
    }
  }

  // Measure only consecutive visible, animated frames. Degrade in two
  // stages so a slow GPU can keep the panel responsive.
  let visible = false,
    frame = 0,
    frames = 0,
    started = 0;
  function checkSpeed(ms) {
    if (still.matches || !gl.shadowMap.enabled) return;
    if (!started) {
      started = ms;
      return;
    }
    frames++;
    const elapsed = ms - started;
    if (elapsed < 2000) return;
    if (elapsed / frames > 24) {
      if (!lowResolution) {
        lowResolution = true;
        size();
      } else {
        gl.shadowMap.enabled = false;
      }
    }
    frames = 0;
    started = ms;
  }
  function resume() {
    cancelAnimationFrame(frame);
    frame = frames = prev = started = 0;
    requestDraw();
  }
  listen(document, "visibilitychange", resume);
  new IntersectionObserver(
    guarded((entries) => {
      visible = entries.at(-1).isIntersecting;
      resume();
    }),
  ).observe(stage);
  document.fonts.ready.then(
    guarded(() => {
      for (const t of tags.values()) t.w = 0;
      requestDraw();
    }),
  );

  function requestDraw() {
    if (visible && !document.hidden && !frame && !failed) frame = requestAnimationFrame(render);
  }
  function render(ms) {
    if (failed) return;
    frame = 0;
    try {
      const dt = Math.min(0.05, (ms - prev) / 1000);
      prev = ms;
      const k = still.matches ? 1 : 1 - Math.exp(-dt * 4.5);
      checkSpeed(ms);
      light(k);
      updateLots(dt, k);
      if (!still.matches) {
        clock += dt;
        requestDraw();
      }
      moveCamera(k);
      cars.forEach((o) => drive(o, clock));
      frameCam();
      placeTags();
      gl.render(scene, cam);
      if (!stage.dataset.ready) {
        cv.hidden = false;
        stage.dataset.ready = "true";
      }
    } catch (error) {
      fail(error);
    }
  }
  sync();
  selectSkill(skillKey());
  new ResizeObserver(guarded(size)).observe(stage);
  size();
}
