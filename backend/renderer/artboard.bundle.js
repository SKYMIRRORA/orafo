var OrafoArtboard = (function(exports) {
	Object.defineProperty(exports, Symbol.toStringTag, { value: "Module" });
	//#region .local/backend-work-product-visual-renderer-20261005-v1/renderer/shared/artboardTextLayout.ts
	/** Shared by the existing renderer and material-start fit gate; no alternate wrapping algorithm. */
	function artboardTextLayout(context, element) {
		const size = element.fontSize ?? 48;
		context.font = `${element.fontWeight ?? 400} ${size}px "${(element.fontFamily ?? "Microsoft YaHei").replaceAll("\"", "")}", sans-serif`;
		context.textBaseline = "top";
		context.letterSpacing = `${element.letterSpacing ?? 0}px`;
		const segmenter = new Intl.Segmenter(void 0, { granularity: "grapheme" });
		const lines = (element.text ?? "").split("\n").flatMap((paragraph) => {
			const out = [];
			let line = "";
			for (const { segment: character } of segmenter.segment(paragraph)) if (line && context.measureText(line + character).width > element.width) {
				out.push(line);
				line = character;
			} else line += character;
			out.push(line);
			return out;
		});
		const advance = size * (element.lineHeight ?? 1.3);
		const metrics = lines.map((line) => context.measureText(line));
		const originX = metrics.reduce((max, m) => Math.max(max, Number.isFinite(m.actualBoundingBoxLeft) ? m.actualBoundingBoxLeft : 0), 0);
		const originY = metrics.reduce((max, m, index) => Math.max(max, Number.isFinite(m.actualBoundingBoxAscent) ? m.actualBoundingBoxAscent - index * size * (element.lineHeight ?? 1.3) : 0), 0);
		return {
			lines,
			advance,
			originX,
			originY,
			fits: originY + lines.length * advance <= element.height && metrics.every((m, index) => {
				const y = originY + index * size * (element.lineHeight ?? 1.3);
				return Number.isFinite(m.width) && originX + m.width <= element.width && (!Number.isFinite(m.actualBoundingBoxLeft) || originX - m.actualBoundingBoxLeft >= 0) && (!Number.isFinite(m.actualBoundingBoxRight) || originX + m.actualBoundingBoxRight <= element.width) && (!Number.isFinite(m.actualBoundingBoxAscent) || y - m.actualBoundingBoxAscent >= 0) && (!Number.isFinite(m.actualBoundingBoxDescent) || y + m.actualBoundingBoxDescent <= element.height);
			})
		};
	}
	//#endregion
	//#region .local/backend-work-product-visual-renderer-20261005-v1/renderer/shared/artboardRenderer.ts
	async function renderArtboard(board, options) {
		await document.fonts.ready;
		const width = Math.round(board.width), height = Math.round(board.height);
		if (!Number.isSafeInteger(width) || !Number.isSafeInteger(height) || width <= 0 || height <= 0 || width * height > 33554432) throw new Error("ARTBOARD_SIZE_INVALID");
		const output = document.createElement("canvas");
		output.width = width;
		output.height = height;
		const c = output.getContext("2d", { colorSpace: "srgb" });
		if (!c) throw new Error("ARTBOARD_CANVAS_UNAVAILABLE");
		c.fillStyle = board.background;
		c.fillRect(0, 0, board.width, board.height);
		for (const element of board.elements) {
			if (element.hidden) continue;
			c.save();
			c.globalAlpha = element.opacity;
			c.translate(element.x + element.width / 2, element.y + element.height / 2);
			c.rotate(element.rotation * Math.PI / 180);
			c.translate(-element.width / 2, -element.height / 2);
			if (element.type === "rect") {
				c.fillStyle = element.color ?? "#e0dfd5";
				c.fillRect(0, 0, element.width, element.height);
			}
			if (element.type === "text") {
				c.beginPath();
				c.rect(0, 0, element.width, element.height);
				c.clip();
				const layout = artboardTextLayout(c, element);
				if (options.requireTextFit && !layout.fits) throw new Error("ARTBOARD_TEXT_OVERFLOW");
				c.fillStyle = element.color ?? "#19372f";
				layout.lines.forEach((line, index) => c.fillText(line, layout.originX, layout.originY + index * (element.fontSize ?? 48) * (element.lineHeight ?? 1.3)));
			}
			if (element.type === "image") {
				const source = await options.loadImage(element);
				if (source) c.drawImage(source, 0, 0, element.width, element.height);
			}
			c.restore();
		}
		return output;
	}
	//#endregion
	exports.renderArtboard = renderArtboard;
	return exports;
})({});
