// A DVD case that turns, and can be turned by hand.
//
// Everything before this was CSS 3D: preserve-3d, backface-visibility, a
// spine plane, perspective, transforms composed by hand. It kept reading as a
// flat picture, because all of it asks the browser to infer a solid out of
// planes. That depends on preserve-3d surviving, on backface-visibility being
// honoured, and on no ancestor filtering or animating opacity, and each of
// those failed here at least once. WebGL is handed six actual faces and a real
// camera, so there is nothing left to infer and no ancestor able to flatten it.
//
// The case is three quarters as wide as it is tall, which is what makes the
// silhouette read as a sleeve rather than a sheet of card, and about a twelfth
// as deep as it is tall.
//
// It stays on screen and stays draggable once the turn lands, beside the
// details panel rather than replaced by it. The canvas back is a texture; the
// panel is live DOM with selectable text and a scrollable piece map, and
// neither is worth giving up for the other.

import * as THREE from "./vendor/three.module.min.js";

const W = 2.25;          // three quarters of H, a DVD sleeve
const H = 3;
const D = 0.26;          // roughly a twelfth of the height, as a case is
const TURN_MS = 1650;    // long enough to actually watch it turn
const TURN_CALM_MS = 950;
const CLOSE_MS = 700;

let renderer = null;
let scene = null;
let camera = null;
let mesh = null;
let raf = 0;
let frontMat = null;
let frontURL = "";
let backMat = null;
let spineMat = null;      // -X: the printed spine
let edgeMat = null;       // +X: the moulded opening edge
let capMat = null;        // +Y and -Y: the top and the bottom
let posterImage = null;   // the decoded poster, shared with the spine so the
                          // same artwork is not loaded twice
let spineTitle = "";
let spin = null;
let onLanded = null;

// Hand rotation. Held while the case is dragged and carried by inertia after,
// so letting go of a moving case coasts it to a stop rather than stopping it
// dead, which is most of what makes an object feel like it has mass.
let dragging = false;
let lastX = 0;
let velocity = 0;
let idleSpin = 0;        // slow drift, only when the user is not touching it

const canvas = document.getElementById("flip-gl");

function reducedMotion() {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function ensureScene() {
  if (renderer) return true;
  // A browser with no WebGL, or a context that refuses, is a real case and not
  // worth throwing over: the caller shows the panel without the turn.
  try {
    renderer = new THREE.WebGLRenderer({ canvas, alpha: true, antialias: true });
  } catch (e) {
    renderer = null;
    return false;
  }
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.PCFSoftShadowMap;

  scene = new THREE.Scene();
  camera = new THREE.PerspectiveCamera(38, 1, 0.1, 100);
  camera.lookAt(0, 0, 0);

  // A key light above and in front, a cooler fill from the left, and a little
  // ambient so the shadowed underside is not black. The edge between the lit
  // top and the dark bottom is what tells the eye which way up the case is.
  scene.add(new THREE.AmbientLight(0x8fa2b8, 0.5));
  const key = new THREE.DirectionalLight(0xffffff, 1.35);
  key.position.set(1.8, 4, 5);
  key.castShadow = true;
  key.shadow.mapSize.set(1024, 1024);
  key.shadow.camera.near = 1;
  key.shadow.camera.far = 20;
  key.shadow.bias = -0.0012;
  scene.add(key);
  const rim = new THREE.DirectionalLight(0x6f9ad6, 0.7);
  rim.position.set(-4, -0.6, 1.6);
  scene.add(rim);

  // A slab for the case to cast onto, so it rests on something.
  const ground = new THREE.Mesh(
    new THREE.PlaneGeometry(16, 16),
    new THREE.ShadowMaterial({ opacity: 0.5 })
  );
  ground.rotation.x = -Math.PI / 2;
  ground.position.y = -H / 2 - 0.02;
  ground.receiveShadow = true;
  scene.add(ground);

  // White, not a dark grey. A basic material multiplies its map by its colour,
  // so a near-black tint here crushes the poster and the panel text to a
  // fraction of their real brightness while the textures load perfectly and
  // nothing looks wrong. The colour here exists only to be a placeholder for
  // the moment before a texture arrives.
  frontMat = new THREE.MeshBasicMaterial({ color: 0xffffff });
  backMat = new THREE.MeshBasicMaterial({ color: 0xffffff });

  // BoxGeometry material order is +X, -X, +Y, -Y, +Z, -Z.
  //
  // Index 4 faces the camera and index 5 is the sleeve's reverse, so the two
  // long edges are the pair either side of them. +X is on the right while the
  // case faces you, which is the opening edge; -X is on the left, which is the
  // spine. Keeping those apart is most of what makes the object read as a case
  // rather than as a slab: a spine carries the title, and the opening edge
  // carries nothing but its moulding.
  const plastic = (map) =>
    new THREE.MeshStandardMaterial({
      color: 0xffffff,
      map: map || null,
      roughness: 0.5,
      metalness: 0.12,
    });
  spineMat = plastic(makeSpineTexture("", null));
  edgeMat = plastic(makeEdgeTexture());
  capMat = plastic(makeCapTexture());
  mesh = new THREE.Mesh(
    new THREE.BoxGeometry(W, H, D),
    [edgeMat, spineMat, capMat, capMat, frontMat, backMat]
  );
  mesh.castShadow = true;
  scene.add(mesh);

  bindDrag();
  window.addEventListener("resize", resize);
  return true;
}

function resize() {
  if (!renderer || !camera) return;
  const r = canvas.getBoundingClientRect();
  const w = Math.max(1, r.width);
  const h = Math.max(1, r.height);
  renderer.setSize(w, h, false);
  camera.aspect = w / h;
  // Distance at which the whole case just fits, with a margin.
  //
  // This was badly wrong before. The old calculation divided the box's
  // dimensions by the viewport's and then multiplied, which has units all over
  // the place and settled on a camera distance of 4.2 regardless of the
  // window. At that distance a three-unit case overflowed the frame, which is
  // why the turn looked like a wall of cardboard sliding past. Framing is now
  // the distance at which the box fits the vertical field of view, or the
  // horizontal one, whichever is further away.
  const halfFov = (camera.fov * Math.PI) / 360;
  const forHeight = (H / 2) / Math.tan(halfFov);
  const forWidth = (W / 2 + D) / (Math.tan(halfFov) * camera.aspect);
  camera.position.z = Math.max(forHeight, forWidth) * 1.16;
  camera.updateProjectionMatrix();
}

// The reverse of the sleeve. Its base is a light card rather than black,
// A poster that cannot be fetched, drawn locally rather than left blank.
// Cross-origin images taint a canvas, so the texture path can fail outright;
// this cannot.
function placeholderTexture(title) {
  const c = document.createElement("canvas");
  c.width = 720;
  c.height = 960;
  const g = c.getContext("2d");
  const grd = g.createLinearGradient(0, 0, 720, 960);
  grd.addColorStop(0, "#232936");
  grd.addColorStop(1, "#10131a");
  g.fillStyle = grd;
  g.fillRect(0, 0, 720, 960);
  g.fillStyle = "rgba(255,255,255,0.05)";
  for (let i = 0; i < 5; i++) g.fillRect(0, 110 + i * 160, 720, 2);
  g.fillStyle = "rgba(255,255,255,0.8)";
  g.font = "600 46px system-ui, sans-serif";
  g.textAlign = "center";
  const words = String(title || "").split(/\s+/);
  const lines = [];
  let line = "";
  for (const w of words) {
    const trial = (line + " " + w).trim();
    if (g.measureText(trial).width > 560) {
      lines.push(line.trim());
      line = w;
    } else line = trial;
  }
  lines.push(line.trim());
  lines.slice(0, 4).forEach((l, i) => g.fillText(l, 360, 460 + i * 56));
  const t = new THREE.CanvasTexture(c);
  t.colorSpace = THREE.SRGBColorSpace;
  return t;
}

// ---- the edges of the case ------------------------------------------------------
//
// A sleeve is a solid, and the two long edges of a solid are not
// interchangeable. One is the spine, which is printed: key art at the top and
// the title running down it, because on a shelf the spine is the only part of a
// case anyone ever sees. The other is the opening edge, which carries nothing
// but black moulding and the recessed grip that lets the two halves be pulled
// apart. Giving both the same grey plastic is what made this read as a slab
// with a poster glued to the front.

const EDGE_W = 128;

function roundRect(g, x, y, w, h, r) {
  const rr = Math.max(0, Math.min(r, w / 2, h / 2));
  g.beginPath();
  g.moveTo(x + rr, y);
  g.lineTo(x + w - rr, y);
  g.arcTo(x + w, y, x + w, y + rr, rr);
  g.lineTo(x + w, y + h - rr);
  g.arcTo(x + w, y + h, x + w - rr, y + h, rr);
  g.lineTo(x + rr, y + h);
  g.arcTo(x, y + h, x, y + h - rr, rr);
  g.lineTo(x, y + rr);
  g.arcTo(x, y, x + rr, y, rr);
  g.closePath();
}

function canvasTexture(c) {
  const t = new THREE.CanvasTexture(c);
  t.colorSpace = THREE.SRGBColorSpace;
  if (renderer) t.anisotropy = renderer.capabilities.getMaxAnisotropy();
  return t;
}

function makeSpineTexture(title, img) {
  const w = EDGE_W;
  const h = Math.round((w / D) * H);
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const g = c.getContext("2d");

  g.fillStyle = "#0d1117";
  g.fillRect(0, 0, w, h);

  // Key art across the top, the way a sleeve carries its artwork up onto the
  // spine, with the title set below it.
  const artH = Math.round(h * 0.26);
  if (img && img.naturalWidth) {
    const sc = Math.max(w / img.naturalWidth, artH / img.naturalHeight);
    const dw = img.naturalWidth * sc;
    const dh = img.naturalHeight * sc;
    g.save();
    g.beginPath();
    g.rect(0, 0, w, artH);
    g.clip();
    g.drawImage(img, (w - dw) / 2, (artH - dh) / 2, dw, dh);
    g.restore();
  } else {
    const grd = g.createLinearGradient(0, 0, 0, artH);
    grd.addColorStop(0, "#243044");
    grd.addColorStop(1, "#111823");
    g.fillStyle = grd;
    g.fillRect(0, 0, w, artH);
  }
  // Fade the art into the ground rather than ending it on a hard line.
  const fade = g.createLinearGradient(0, artH * 0.55, 0, artH);
  fade.addColorStop(0, "rgba(13,17,23,0)");
  fade.addColorStop(1, "#0d1117");
  g.fillStyle = fade;
  g.fillRect(0, 0, w, artH);

  g.fillStyle = "rgba(0,164,220,0.9)";
  g.fillRect(0, artH, w, 3);

  const name = String(title || "").trim();
  if (name) {
    g.save();
    g.textAlign = "left";
    g.textBaseline = "middle";
    // Shrink to fit rather than run off the end: a title that does not fit is a
    // title nobody can read, which defeats the point of printing it.
    const margin = Math.round(h * 0.05);
    const run = h - artH - margin * 2;
    let size = 62;
    let text = name;
    g.font = `800 ${size}px system-ui, sans-serif`;
    while (size > 22 && g.measureText(text).width > run) {
      size -= 2;
      g.font = `800 ${size}px system-ui, sans-serif`;
    }
    if (g.measureText(text).width > run) {
      while (text.length > 6 && g.measureText(text.slice(0, -1) + "…").width > run) {
        text = text.slice(0, -1);
      }
      text += "…";
    }
    // Centred down the spine, so a short title does not leave the lower half of
    // the case bare.
    const used = g.measureText(text).width;
    g.translate(w * 0.5, artH + margin + Math.max(0, Math.round((run - used) / 2)));
    // Rotated so it reads downwards down the spine, which is how a shelf of
    // cases is read.
    g.rotate(Math.PI / 2);
    g.fillStyle = "#f4f7fb";
    g.fillText(text, 0, 0);
    g.restore();
  }

  // Darkened along both sides so the flat face reads as the curved edge of a
  // moulded case rather than a flat strip of colour.
  const shade = g.createLinearGradient(0, 0, w, 0);
  shade.addColorStop(0, "rgba(0,0,0,0.55)");
  shade.addColorStop(0.2, "rgba(0,0,0,0)");
  shade.addColorStop(0.8, "rgba(0,0,0,0)");
  shade.addColorStop(1, "rgba(0,0,0,0.55)");
  g.fillStyle = shade;
  g.fillRect(0, 0, w, h);

  return canvasTexture(c);
}

function makeEdgeTexture() {
  const w = EDGE_W;
  const h = Math.round((w / D) * H);
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const g = c.getContext("2d");

  // Black plastic seen across the depth of the case: the front lip catches the
  // light, the middle falls away, the back lip turns up again.
  const base = g.createLinearGradient(0, 0, w, 0);
  base.addColorStop(0, "#2b323e");
  base.addColorStop(0.15, "#181d26");
  base.addColorStop(0.32, "#0b0e13");
  base.addColorStop(1, "#090b0f");
  g.fillStyle = base;
  g.fillRect(0, 0, w, h);

  // The grip: a channel cut into the edge, stopping short of both corners and
  // rounded at the ends, so it reads as moulded rather than as a stripe painted
  // on. This is the only thing that says which edge opens.
  const cx = Math.round(w * 0.2);
  const cw = Math.round(w * 0.47);
  const y0 = Math.round(h * 0.035);
  const y1 = h - Math.round(h * 0.035);
  g.save();
  roundRect(g, cx, y0, cw, y1 - y0, Math.round(cw / 2));
  g.clip();
  const chan = g.createLinearGradient(cx, 0, cx + cw, 0);
  chan.addColorStop(0, "#04060a");
  chan.addColorStop(0.62, "#0d1117");
  chan.addColorStop(0.9, "#2d3542");
  chan.addColorStop(1, "#1b212b");
  g.fillStyle = chan;
  g.fillRect(cx, y0, cw, y1 - y0);
  // Shadow cast into the channel by the lip in front of it.
  g.fillStyle = "rgba(0,0,0,0.6)";
  g.fillRect(cx, y0, Math.round(cw * 0.22), y1 - y0);
  g.restore();

  // A hairline where the light catches the far wall of the cut.
  g.strokeStyle = "rgba(255,255,255,0.10)";
  g.lineWidth = Math.max(1, w * 0.013);
  roundRect(g, cx, y0, cw, y1 - y0, Math.round(cw / 2));
  g.stroke();

  // The seam along which the two halves of the case meet.
  g.fillStyle = "rgba(0,0,0,0.65)";
  g.fillRect(Math.round(w * 0.84), 0, 2, h);
  g.fillStyle = "rgba(255,255,255,0.05)";
  g.fillRect(Math.round(w * 0.84) + 2, 0, 1, h);

  return canvasTexture(c);
}

function makeCapTexture() {
  const w = 1024;
  const h = Math.max(8, Math.round((w / W) * D));
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const g = c.getContext("2d");

  // The top and the bottom of a case: the same plastic, closed along a seam.
  const grd = g.createLinearGradient(0, 0, 0, h);
  grd.addColorStop(0, "#2b323e");
  grd.addColorStop(0.4, "#171c25");
  grd.addColorStop(1, "#090b0f");
  g.fillStyle = grd;
  g.fillRect(0, 0, w, h);
  g.fillStyle = "rgba(0,0,0,0.55)";
  g.fillRect(0, Math.round(h * 0.5), w, Math.max(1, Math.round(h * 0.05)));
  g.fillStyle = "rgba(255,255,255,0.05)";
  g.fillRect(0, Math.round(h * 0.55), w, 1);

  return canvasTexture(c);
}

// The spine is printed from the same poster the front is, so the two faces of
// the case cannot end up disagreeing about which film it is. Cheap enough to
// repaint when either the title or the artwork turns up.
function paintSpine() {
  if (!spineMat) return;
  if (spineMat.map) spineMat.map.dispose();
  spineMat.map = makeSpineTexture(spineTitle, posterImage);
  spineMat.needsUpdate = true;
}

function setFront(url, title) {
  // The title goes onto the spine immediately and is reprinted if the poster
  // arrives, so the spine is never blank and never keeps a stale film's art.
  frontURL = url || "";
  spineTitle = title || "";
  posterImage = null;
  paintSpine();
  if (!url) {
    frontMat.map = placeholderTexture(title);
    frontMat.needsUpdate = true;
    return;
  }
  new THREE.TextureLoader().setCrossOrigin("anonymous").load(
    url,
    (tex) => {
      tex.colorSpace = THREE.SRGBColorSpace;
      tex.anisotropy = renderer.capabilities.getMaxAnisotropy();
      frontMat.map = tex;
      frontMat.needsUpdate = true;
      // The decoded poster is reused for the spine rather than loaded a second
      // time. Cross-origin is already set, so a load that succeeded is a canvas
      // that will not taint.
      posterImage = tex.image;
      paintSpine();
    },
    undefined,
    () => {
      // The poster is the front of a case that is mid-turn. A quiet grey
      // placeholder is wrong; a blank white face is neither.
      frontMat.map = placeholderTexture(title);
      frontMat.needsUpdate = true;
    }
  );
}

// paintBack takes a 2D context and draws the reverse of the sleeve. It is
// supplied by the dashboard so the formatting helpers stay in one place; this
// module only knows about geometry and lighting.
function paintBack(painter) {
  if (!backMat) return;
  const w = 1024;
  const h = Math.round((w / W) * H);
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const g = c.getContext("2d");
  painter(g, w, h);
  if (backMat.map) backMat.map.dispose();
  const t = new THREE.CanvasTexture(c);
  t.colorSpace = THREE.SRGBColorSpace;
  t.anisotropy = renderer.capabilities.getMaxAnisotropy();
  backMat.map = t;
  backMat.needsUpdate = true;
}

// ---- dragging -----------------------------------------------------------------

function bindDrag() {
  if (canvas.__dragBound) return;
  canvas.__dragBound = true;
  canvas.style.touchAction = "none";
  canvas.style.cursor = "grab";

  canvas.addEventListener("pointerdown", (e) => {
    if (spin) return;               // let the turn finish first
    dragging = true;
    lastX = e.clientX;
    velocity = 0;
    canvas.setPointerCapture(e.pointerId);
    canvas.style.cursor = "grabbing";
  });

  canvas.addEventListener("pointermove", (e) => {
    if (!dragging || !mesh) return;
    const dx = e.clientX - lastX;
    lastX = e.clientX;
    // Full turn per roughly half the canvas width, which is about the rate a
    // hand actually turns something.
    const perPixel = Math.PI / 220;
    mesh.rotation.y += dx * perPixel;
    velocity = dx * perPixel;
  });

  const release = (e) => {
    if (!dragging) return;
    dragging = false;
    canvas.style.cursor = "grab";
    if (e && e.pointerId != null && canvas.hasPointerCapture(e.pointerId)) {
      canvas.releasePointerCapture(e.pointerId);
    }
  };
  canvas.addEventListener("pointerup", release);
  canvas.addEventListener("pointercancel", release);
  // A click with no drag should not spin the case: that reads as a glitch
  // rather than a gesture.
  canvas.addEventListener("click", (e) => {
    if (Math.abs(velocity) > 0.004) e.stopPropagation();
  });
}

// ---- animation ----------------------------------------------------------------

function frame(now) {
  raf = requestAnimationFrame(frame);
  if (!renderer) return;

  if (spin) {
    const t = Math.min(1, Math.max(0, (now - spin.start) / spin.dur));
    // Ease in, hold the turn steady, settle out. A single ramp reads as
    // mechanical; the eye wants to follow the corner around and then watch it
    // come to rest.
    const e = t < 0.42
      ? 2.2 * t * t
      : 1 - Math.pow(-2.2 * (t - 1), 3) / 2.2;
    mesh.rotation.y = spin.from + (spin.to - spin.from) * e;
    mesh.rotation.x = Math.sin(Math.PI * t) * spin.tilt;
    renderer.render(scene, camera);
    if (t >= 1) {
      mesh.rotation.x = 0;
      const done = spin.done;
      spin = null;
      if (done) done();
    }
    return;
  }

  if (dragging) {
    renderer.render(scene, camera);
    return;
  }

  // Coasting. Exponential decay so it settles rather than oscillating, and a
  // floor below which it is stopped outright so the case does not creep.
  if (Math.abs(velocity) > 0.0004) {
    mesh.rotation.y += velocity;
    velocity *= 0.94;
  } else {
    velocity = 0;
  }
  renderer.render(scene, camera);
}

function run(from, to, dur, tilt, done) {
  if (!mesh) {
    if (done) done();
    return;
  }
  spin = { start: performance.now(), from, to, dur, tilt, done };
}

function settle(y, tilt) {
  if (!mesh) return;
  mesh.rotation.y = y;
  mesh.rotation.x = tilt || 0;
  renderer.render(scene, camera);
}

function kick() {
  cancelAnimationFrame(raf);
  raf = requestAnimationFrame(frame);
}

const box = {
  warned: false,

  open(opts) {
    onLanded = opts.onLanded;
    box.disposed = false;
    // The scene is built whether or not the turn is animated. Building it is
    // not motion, and skipping it left the materials null for the texture
    // setters to trip over, which threw before the turn could start and left
    // the overlay on an empty canvas.
    if (!ensureScene()) {
      if (!box.warned) {
        box.warned = true;
        console.warn("WebGL unavailable; the title panel will open without the case.");
      }
      canvas.hidden = true;
      if (onLanded) onLanded();
      onLanded = null;
      return;
    }
    const calm = reducedMotion();
    canvas.hidden = false;
    resize();
    setFront(opts.posterURL, opts.title);
    paintBack(opts.paintBack);
    // Start turned to whatever the pointer left off at, so a reopened case
    // does not snap back to square on.
    const startY = mesh.rotation.y;
    velocity = 0;
    kick();
    settle(startY, 0);
    // One full turn from wherever it currently sits, landing square on the
    // back.
    const to = Math.ceil(startY / Math.PI + 1) * Math.PI;
    run(startY, to, calm ? TURN_CALM_MS : TURN_MS, calm ? 0 : 0.13, () => {
      if (onLanded) onLanded();
      onLanded = null;
    });
  },

  // Called when the artwork fetch lands, which is after the turn has usually
  // started. The first pass is drawn from whatever was known at open time,
  // which is often nothing, so without this the reverse of the case says
  // "no synopsis available" next to a panel two inches away that has one.
  updateBack(painter) {
    if (!backMat || canvas.hidden) return;
    paintBack(painter);
  },

  // The poster can resolve after the case is already open, which is the usual
  // case for a download that was just added. Replacing the front only when the
  // URL actually changed keeps the per-poll repaint cheap.
  updateFront(url, title) {
    if (!frontMat || canvas.hidden) return;
    const next = url || "";
    if (!next || next === frontURL) return;
    setFront(next, title || spineTitle);
  },

  // The artwork lands after the turn has usually started, so the spine is first
  // printed from a release name. This reprints it once the real title is known,
  // so the spine does not read "Venom.Let.There.Be.Carnage.2021.1080p" while the
  // panel beside the case reads "Venom: Let There Be Carnage".
  updateSpine(title) {
    if (!spineMat || canvas.hidden) return;
    const next = title || spineTitle;
    if (next === spineTitle) return;
    spineTitle = next;
    paintSpine();
  },

  close(opts) {
    const done = opts && opts.onDone;
    if (!renderer || !mesh) {
      canvas.hidden = true;
      if (done) done();
      return;
    }
    const calm = reducedMotion();
    resize();
    run(mesh.rotation.y, Math.round(mesh.rotation.y / Math.PI) * Math.PI,
        calm ? 320 : CLOSE_MS, calm ? 0 : 0.08, () => {
      canvas.hidden = true;
      if (done) done();
    });
  },

  dispose() {
    cancelAnimationFrame(raf);
    spin = null;
    // Flipped so a still that was in flight when the panel closed does not
    // repaint a torn-down scene.
    box.disposed = true;
    if (!renderer) return;
    scene.traverse((o) => {
      if (o.geometry) o.geometry.dispose();
      const m = o.material;
      if (!m) return;
      for (const mat of Array.isArray(m) ? m : [m]) {
        if (mat.map) mat.map.dispose();
        mat.dispose();
      }
    });
    renderer.dispose();
    renderer = null;
    scene = null;
    mesh = null;
    frontMat = null;
    backMat = null;
    spineMat = null;
    edgeMat = null;
    capMat = null;
    posterImage = null;
    canvas.hidden = true;
  },
};

window.__mtvBox = box;
window.dispatchEvent(new CustomEvent("mtv:box-ready", { detail: box }));