// The town is an optional view. Forms and navigation initialize independently.
const stage = document.getElementById("town");
const cv = stage.querySelector("canvas");
const root = document.documentElement;
let failed = false;
function fail(error) {
  if (failed) return;
  failed = true;
  cv.hidden = true;
  delete stage.dataset.ready;
  console.warn("Town unavailable", error);
}

import("./vendor/three-0.160.0.module.min.js").then(start).catch(fail);

function start(THREE) {
  const V3 = THREE.Vector3;
  const rnd = (
    (s) => () =>
      (s = (s * 16807) % 2147483647) / 2147483647
  )(4242);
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

  const view = { az: 0.78, azTo: 0.78, el: 0.76, x: 0, z: 0, tx: 0, tz: 0, zoom: 1, zTo: 1 };
  let W, H;
  function size() {
    W = stage.clientWidth;
    H = stage.clientHeight;
    gl.setPixelRatio(Math.min(devicePixelRatio, W < 900 ? 1.6 : 2));
    gl.setSize(W, H, false);
    requestDraw();
  }
  function frameCam() {
    const wide = innerWidth >= 900,
      pw = wide ? 420 : 0,
      head = wide ? 0 : 60,
      u = Math.max(107 / (W - pw), 92 / (H - head)) / view.zoom;
    cam.left = ((-W + pw) / 2) * u;
    cam.right = ((W + pw) / 2) * u;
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
    day: Math.round(form.elements.add_day.value * 10),
    night: Math.round(form.elements.add_night.value * 10),
  };

  function plan() {
    const start = Math.min(600, state.credited);
    const pending = Math.min(state.weekLeft, draft.day + draft.night, 600 - start);
    const end = start + pending;
    const nightStart = end - Math.min(pending, draft.night);
    stage.dataset.ghosts = pending;
    houses.forEach(({ preview }, i) => {
      const lo = i * 10;
      const height = clamp((end - lo) / 10);
      preview.visible = height > clamp((start - lo) / 10);
      preview.material = ghost[Number(lo + 10 > nightStart && end > nightStart)];
      preview.scale.set(Math.min(1, 0.4 + height), height, Math.min(1, 0.4 + height));
    });
    requestDraw();
  }

  function sync() {
    const next = document.getElementById("town-state");
    if (!next || next === stateNode) return;
    const initial = !stateNode;
    stateNode = next;
    state = JSON.parse(next.dataset.town);
    houses.forEach((b, i) => {
      b.to = clamp((state.credited - i * 10) / 10);
      if (initial) b.now = b.to;
      b.body.geometry = state.houses[i] === "n" ? b.nite : b.day;
    });
    lamps.forEach((lamp, i) => (lamp.lit = clamp((state.night - i * 10) / 10)));
    if (state.celebrate && !still.matches) ripple = 0;
    plan();
  }
  document.addEventListener("permitpal:draft", (e) => {
    draft = e.detail;
    plan();
  });
  document.addEventListener("htmx:afterSettle", sync);
  still.addEventListener("change", requestDraw);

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
      drawn += b.now * 10;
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
  let frame = 0;
  function requestDraw() {
    if (!frame && !failed) frame = requestAnimationFrame(render);
  }
  function render(ms) {
    frame = 0;
    try {
      const dt = Math.min(0.05, (ms - prev) / 1000);
      prev = ms;
      const k = still.matches ? 1 : 1 - Math.exp(-dt * 4.5);
      updateLots(dt, k);
      frameCam();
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
  new ResizeObserver(size).observe(stage);
  size();
}
