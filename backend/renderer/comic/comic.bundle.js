var OrafoComic = (() => {
  var __defProp = Object.defineProperty;
  var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
  var __getOwnPropNames = Object.getOwnPropertyNames;
  var __hasOwnProp = Object.prototype.hasOwnProperty;
  var __export = (target, all) => {
    for (var name in all)
      __defProp(target, name, { get: all[name], enumerable: true });
  };
  var __copyProps = (to, from, except, desc) => {
    if (from && typeof from === "object" || typeof from === "function") {
      for (let key of __getOwnPropNames(from))
        if (!__hasOwnProp.call(to, key) && key !== except)
          __defProp(to, key, { get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
    }
    return to;
  };
  var __toCommonJS = (mod) => __copyProps(__defProp({}, "__esModule", { value: true }), mod);

  // .local/backend-work-comic-renderer-20261006-v1/renderer/comic/shared/comicRenderer.ts
  var comicRenderer_exports = {};
  __export(comicRenderer_exports, {
    placementTransform: () => placementTransform,
    renderComic: () => renderComic
  });

  // .local/backend-work-comic-renderer-20261006-v1/renderer/shared/artboardTextLayout.ts
  function artboardTextLayout(context, element) {
    const size = element.fontSize ?? 48;
    context.font = `${element.fontWeight ?? 400} ${size}px "${(element.fontFamily ?? "Microsoft YaHei").replaceAll('"', "")}", sans-serif`;
    context.textBaseline = "top";
    context.letterSpacing = `${element.letterSpacing ?? 0}px`;
    const segmenter = new Intl.Segmenter(void 0, { granularity: "grapheme" });
    const lines = (element.text ?? "").split("\n").flatMap((paragraph) => {
      const out = [];
      let line = "";
      for (const { segment: character } of segmenter.segment(paragraph)) {
        if (line && context.measureText(line + character).width > element.width) {
          out.push(line);
          line = character;
        } else line += character;
      }
      out.push(line);
      return out;
    });
    const advance = size * (element.lineHeight ?? 1.3);
    const metrics = lines.map((line) => context.measureText(line));
    const originX = metrics.reduce((max, m) => Math.max(max, Number.isFinite(m.actualBoundingBoxLeft) ? m.actualBoundingBoxLeft : 0), 0);
    const originY = metrics.reduce((max, m, index) => Math.max(max, Number.isFinite(m.actualBoundingBoxAscent) ? m.actualBoundingBoxAscent - index * size * (element.lineHeight ?? 1.3) : 0), 0);
    const fits = originY + lines.length * advance <= element.height && metrics.every((m, index) => {
      const y = originY + index * size * (element.lineHeight ?? 1.3);
      return Number.isFinite(m.width) && originX + m.width <= element.width && (!Number.isFinite(m.actualBoundingBoxLeft) || originX - m.actualBoundingBoxLeft >= 0) && (!Number.isFinite(m.actualBoundingBoxRight) || originX + m.actualBoundingBoxRight <= element.width) && (!Number.isFinite(m.actualBoundingBoxAscent) || y - m.actualBoundingBoxAscent >= 0) && (!Number.isFinite(m.actualBoundingBoxDescent) || y + m.actualBoundingBoxDescent <= element.height);
    });
    return { lines, advance, originX, originY, fits };
  }

  // .local/backend-work-comic-renderer-20261006-v1/renderer/comic/shared/comicRenderer.ts
  function placementTransform(frame, source, fit, crop) {
    const r = fit === "crop" ? crop : { x: 0, y: 0, width: source.width, height: source.height };
    if (!r || r.x < 0 || r.y < 0 || r.width <= 0 || r.height <= 0 || r.x + r.width > source.width || r.y + r.height > source.height) throw Error("COMIC_CROP_INVALID");
    const scale = fit === "crop" ? Math.max(frame.width / r.width, frame.height / r.height) : Math.min(frame.width / r.width, frame.height / r.height);
    return { source: r, scale, x: frame.x + (frame.width - r.width * scale) / 2, y: frame.y + (frame.height - r.height * scale) / 2, width: r.width * scale, height: r.height * scale };
  }
  function canvasFor(b) {
    const canvas = document.createElement("canvas");
    canvas.width = b.width;
    canvas.height = b.height;
    const ctx = canvas.getContext("2d", { colorSpace: "srgb" });
    if (!ctx) throw Error("COMIC_CANVAS_UNAVAILABLE");
    return { canvas, ctx };
  }
  function balloon(c, l) {
    const b = l.balloon;
    c.fillStyle = b.fill;
    c.strokeStyle = b.stroke;
    c.lineWidth = b.strokeWidth;
    if (b.tail) {
      const p = b.tail.points;
      c.beginPath();
      c.moveTo(p[0].x, p[0].y);
      if (b.tail.kind === "line") c.lineTo(p[1].x, p[1].y);
      if (b.tail.kind === "quadratic") c.quadraticCurveTo(p[1].x, p[1].y, p[2].x, p[2].y);
      if (b.tail.kind === "cubic") c.bezierCurveTo(p[1].x, p[1].y, p[2].x, p[2].y, p[3].x, p[3].y);
      if (b.strokeWidth > 0) c.stroke();
    }
    c.beginPath();
    if (b.shape === "ellipse") c.ellipse(l.width / 2, l.height / 2, l.width / 2, l.height / 2, 0, 0, Math.PI * 2);
    else if (b.shape === "rounded-rect") c.roundRect(0, 0, l.width, l.height, Math.min(b.radius, l.width / 2, l.height / 2));
    else {
      const p = b.points;
      c.moveTo(p[0].x, p[0].y);
      for (const q of p.slice(1)) c.lineTo(q.x, q.y);
      c.closePath();
    }
    c.fill();
    if (b.strokeWidth > 0) c.stroke();
  }
  async function renderComic(page, panels, mode, options) {
    await document.fonts.ready;
    const byID = new Map(panels.map((p) => [p.entityId, p])), cache = /* @__PURE__ */ new Map();
    const draw = async (board, isPage) => {
      const { canvas, ctx: c } = canvasFor(board);
      if (mode !== "lettering" && board.background !== "transparent") {
        c.fillStyle = board.background;
        c.fillRect(0, 0, board.width, board.height);
      }
      for (const l of board.elements ?? []) {
        if (l.hidden || l.opacity === 0) continue;
        if (mode === "artwork" && (l.type === "text" || l.type === "balloon")) continue;
        if (mode === "lettering" && (l.type === "image" || l.type === "rect")) continue;
        c.save();
        c.globalAlpha = l.opacity;
        c.translate(l.x + l.width / 2, l.y + l.height / 2);
        c.rotate(l.rotation * Math.PI / 180);
        c.translate(-l.width / 2, -l.height / 2);
        if (l.type === "panel") {
          if (!isPage) throw Error("COMIC_RECURSIVE_PANEL");
          const p = l.placement;
          if (!p.empty) {
            const source = byID.get(p.sourceEntityId);
            if (!source) throw Error("COMIC_PANEL_MISSING");
            let rendered = cache.get(source.entityId);
            if (!rendered) {
              rendered = await draw(source.properties, false);
              cache.set(source.entityId, rendered);
            }
            const t = placementTransform({ x: 0, y: 0, width: l.width, height: l.height }, source.properties, p.fit, p.sourceCrop);
            c.save();
            if (p.clipToFrame || p.fit === "crop") {
              c.beginPath();
              c.rect(0, 0, l.width, l.height);
              c.clip();
            }
            c.drawImage(rendered, t.source.x, t.source.y, t.source.width, t.source.height, t.x, t.y, t.width, t.height);
            c.restore();
          }
          if (mode !== "lettering" && p.borderWidth > 0) {
            c.strokeStyle = p.borderColor;
            c.lineWidth = p.borderWidth;
            const inset = p.borderWidth / 2;
            c.strokeRect(inset, inset, Math.max(0, l.width - p.borderWidth), Math.max(0, l.height - p.borderWidth));
          }
        } else if (l.type === "image") c.drawImage(await options.loadImage(l.assetId), 0, 0, l.width, l.height);
        else if (l.type === "rect") {
          c.fillStyle = l.color;
          c.fillRect(0, 0, l.width, l.height);
        } else if (l.type === "balloon") balloon(c, l);
        else if (l.type === "text") {
          c.beginPath();
          c.rect(0, 0, l.width, l.height);
          c.clip();
          const text = { ...l, fontFamily: options.fontFamily(l.fontFamily) };
          const layout = artboardTextLayout(c, text);
          if (options.requireTextFit !== false && !layout.fits) throw Error("COMIC_TEXT_OVERFLOW");
          c.fillStyle = l.color;
          layout.lines.forEach((line, index) => c.fillText(line, layout.originX, layout.originY + index * layout.advance));
        } else throw Error("COMIC_LAYER_INVALID");
        c.restore();
      }
      return canvas;
    };
    const result = await draw(page.properties, true);
    for (const c of cache.values()) {
      c.width = 0;
      c.height = 0;
    }
    return result;
  }
  return __toCommonJS(comicRenderer_exports);
})();
