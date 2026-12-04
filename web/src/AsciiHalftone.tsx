import { useEffect, useRef } from 'react';

type FrameDrawer = (ctx: CanvasRenderingContext2D, elapsed: number) => void;

/**
 * Draws a crisp horizontal halftone bar stack (1 to 5 bands) inside a raster cell.
 * Produces bold, uniform-width raster bars with high visual contrast.
 */
function drawHalftoneCell(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  cellW: number,
  cellH: number,
  lum: number,
  fillStyle: string
) {
  const barW = Math.max(2, cellW - 1.5);
  const padY = 0.7;
  const innerH = cellH - padY * 2;
  ctx.fillStyle = fillStyle;

  if (lum >= 0.85) {
    const bandH = innerH * 0.44;
    ctx.fillRect(x, y + padY, barW, bandH);
    ctx.fillRect(x, y + padY + innerH - bandH, barW, bandH);
    return;
  }

  const count = lum >= 0.66 ? 4 : lum >= 0.48 ? 3 : lum >= 0.3 ? 2 : 1;
  const barH = count >= 3 ? 1.55 : 1.7;
  if (count === 1) {
    ctx.fillRect(x, y + cellH * 0.5 - barH * 0.5, barW, barH);
    return;
  }

  const step = (innerH - barH) / (count - 1);
  for (let i = 0; i < count; i++) {
    ctx.fillRect(x, y + padY + i * step, barW, barH);
  }
}

/**
 * Shared IntersectionObserver + requestAnimationFrame lifecycle for 3D halftone canvases.
 */
function startCanvasLoop(
  canvas: HTMLCanvasElement,
  ctx: CanvasRenderingContext2D,
  reduce: boolean,
  staticElapsed: number,
  drawFrame: FrameDrawer
) {
  const animState = {
    rafId: 0,
    inView: true,
    start: performance.now(),
  };

  const tick = (time: number) => {
    const elapsed = reduce ? staticElapsed : (time - animState.start) * 0.001;
    drawFrame(ctx, elapsed);
    if (!reduce && animState.inView) {
      animState.rafId = window.requestAnimationFrame(tick);
    }
  };

  const obs = new IntersectionObserver(
    (entries) => {
      const visible = entries.some((e) => e.isIntersecting);
      animState.inView = visible;
      if (visible && !reduce && !animState.rafId) {
        animState.start = performance.now();
        animState.rafId = window.requestAnimationFrame(tick);
      } else if (!visible && animState.rafId) {
        window.cancelAnimationFrame(animState.rafId);
        animState.rafId = 0;
      }
    },
    { threshold: 0.03 }
  );

  obs.observe(canvas);
  tick(performance.now());

  return () => {
    obs.disconnect();
    if (animState.rafId) {
      window.cancelAnimationFrame(animState.rafId);
    }
  };
}

/**
 * 60fps 3D halftone stacked container / server rack illustration.
 * Highlights the active deployment tier (0..2) with TORQ orange hardware accents.
 */
export function AsciiServerStackCanvas({
  reduce,
  activeTier = 0,
}: {
  reduce: boolean;
  activeTier?: number;
}) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const tierRef = useRef(activeTier);

  useEffect(() => {
    tierRef.current = activeTier;
  }, [activeTier]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const cols = 52;
    const rows = 46;
    const cellW = 6.6;
    const cellH = 8.8;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);

    canvas.width = Math.round(cols * cellW * dpr);
    canvas.height = Math.round(rows * cellH * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

    const zbuf = new Float32Array(cols * rows);
    const lbuf = new Float32Array(cols * rows);
    const kindBuf = new Uint8Array(cols * rows); // 0=body, 1=active orange LED, 2=recessed slit

    const hx = 0.82;
    const hy = 0.14;
    const hz = 0.42;
    const tierCenters = [0.88, 0.0, -0.88];

    const projectPoint = (
      x0: number,
      y0: number,
      z0: number,
      nx0: number,
      ny0: number,
      nz0: number,
      kind: number,
      cY: number,
      sY: number,
      cX: number,
      sX: number
    ) => {
      // Rotate Y then gentle isometric X keeping clean horizontal air gaps between all 3 servers
      const x1 = x0 * cY + z0 * sY;
      const z1 = -x0 * sY + z0 * cY;
      const nx1 = nx0 * cY + nz0 * sY;
      const nz1 = -nx0 * sY + nz0 * cY;

      const y2 = y0 * cX - z1 * sX;
      const z2 = y0 * sX + z1 * cX;
      const ny2 = ny0 * cX - nz1 * sX;
      const nz2 = ny0 * sX + nz1 * cX;

      if (nz2 < -0.02) return;

      const depth = 4.2 + z2 * 0.45;
      const invZ = 1 / depth;
      const sx = Math.floor(cols * 0.5 + x1 * 56 * invZ);
      const sy = Math.floor(rows * 0.5 - y2 * 40 * invZ);

      if (sx < 0 || sx >= cols || sy < 0 || sy >= rows) return;
      const idx = sy * cols + sx;
      if (invZ <= (zbuf[idx] ?? -Infinity)) return;

      zbuf[idx] = invZ;
      kindBuf[idx] = kind;

      // Distinct per-face shading: top roof (light), front bezel (thick solid), side bevel (mid-ribbed)
      if (ny0 > 0.5) {
        lbuf[idx] = 0.38;
      } else if (Math.abs(nz0) > 0.5) {
        lbuf[idx] = Math.min(0.9, 0.72 + Math.max(0, nz2 * 0.18 + nx1 * 0.05));
      } else {
        lbuf[idx] = Math.max(0.28, Math.min(0.7, 0.52 + ny2 * 0.12));
      }
    };

    const stepU = 0.022;
    const stepV = 0.022;

    return startCanvasLoop(canvas, ctx, reduce, 0.45, (context, elapsed) => {
      const rotY = 0.58 + Math.sin(elapsed * 0.7) * 0.36;
      const rotX = 0.18 + Math.cos(elapsed * 0.5) * 0.04;

      const cY = Math.cos(rotY);
      const sY = Math.sin(rotY);
      const cX = Math.cos(rotX);
      const sX = Math.sin(rotX);

      zbuf.fill(-Infinity);
      lbuf.fill(-1);
      kindBuf.fill(0);

      const currentTier = tierRef.current;

      tierCenters.forEach((yc, tierIdx) => {
        const isCurrent = tierIdx === currentTier;

        // Top & Bottom faces (y = yc +- hy)
        for (const sySign of [1, -1]) {
          const yVal = yc + sySign * hy;
          for (let lx = -hx; lx <= hx; lx += stepU) {
            for (let lz = -hz; lz <= hz; lz += stepV) {
              projectPoint(lx, yVal, lz, 0, sySign, 0, 0, cY, sY, cX, sX);
            }
          }
        }

        // Front & Back faces (z = +- hz)
        for (const szSign of [1, -1]) {
          const zVal = szSign * hz;
          for (let lx = -hx; lx <= hx; lx += stepU) {
            for (let ly = -hy; ly <= hy; ly += stepV) {
              let kind = 0;
              if (szSign === 1) {
                // Crisp orange hardware beacon bar on front-left of the active server/container blade
                if (lx >= -0.72 && lx <= -0.26 && Math.abs(ly) <= 0.065) {
                  kind = isCurrent ? 1 : 2;
                }
                // Subtle drive-bay slot groove on front-right
                else if (lx >= 0.04 && lx <= 0.7 && Math.abs(ly) <= 0.03) {
                  kind = 2;
                }
              }
              projectPoint(lx, yc + ly, zVal, 0, 0, szSign, kind, cY, sY, cX, sX);
            }
          }
        }

        // Left & Right faces (x = +- hx)
        for (const sxSign of [1, -1]) {
          const xVal = sxSign * hx;
          for (let lz = -hz; lz <= hz; lz += stepU) {
            for (let ly = -hy; ly <= hy; ly += stepV) {
              const isEdgeAccent = isCurrent && sxSign === -1 && lz > 0.25 && Math.abs(ly) <= 0.055;
              projectPoint(xVal, yc + ly, lz, sxSign, 0, 0, isEdgeAccent ? 1 : 0, cY, sY, cX, sX);
            }
          }
        }
      });

      context.clearRect(0, 0, cols * cellW, rows * cellH);

      for (let r = 0; r < rows; r++) {
        for (let c = 0; c < cols; c++) {
          const idx = r * cols + c;
          const lum = lbuf[idx];
          if (lum === undefined || lum < 0) continue;

          const kind = kindBuf[idx];
          if (kind === 2) {
            drawHalftoneCell(
              context,
              c * cellW,
              r * cellH,
              cellW,
              cellH,
              0.24,
              'rgba(74, 56, 245, 0.38)'
            );
            continue;
          }

          const color =
            kind === 1
              ? 'rgba(255, 90, 31, 0.98)'
              : `rgba(74, 56, 245, ${(0.84 + lum * 0.16).toFixed(2)})`;
          drawHalftoneCell(
            context,
            c * cellW,
            r * cellH,
            cellW,
            cellH,
            kind === 1 ? 0.92 : lum,
            color
          );
        }
      }
    });
  }, [reduce]);

  return (
    <canvas
      ref={canvasRef}
      className="tq-ascii-hourglass"
      aria-label="Animated 3D halftone self-hosted server and container stack illustration"
    />
  );
}

/**
 * Large ambient 3D halftone torus backdrop for the dark CTA & FAQ section.
 */
export function AsciiTorusBgCanvas({ reduce }: { reduce: boolean }) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const cols = 68;
    const rows = 48;
    const cellW = 10;
    const cellH = 12.5;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);

    canvas.width = Math.round(cols * cellW * dpr);
    canvas.height = Math.round(rows * cellH * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

    const zbuf = new Float32Array(cols * rows);
    const lbuf = new Float32Array(cols * rows);
    const R1 = 1.12;
    const R2 = 0.46;

    return startCanvasLoop(canvas, ctx, reduce, 0.9, (context, elapsed) => {
      const A = 0.58 + elapsed * 0.22;
      const B = 0.34 + elapsed * 0.14;

      const cA = Math.cos(A);
      const sA = Math.sin(A);
      const cB = Math.cos(B);
      const sB = Math.sin(B);

      zbuf.fill(-Infinity);
      lbuf.fill(-1);

      for (let theta = 0; theta < Math.PI * 2; theta += 0.08) {
        const ct = Math.cos(theta);
        const st = Math.sin(theta);
        const circleX = R1 + R2 * ct;
        const circleY = R2 * st;

        for (let phi = 0; phi < Math.PI * 2; phi += 0.04) {
          const cp = Math.cos(phi);
          const sp = Math.sin(phi);

          const x = circleX * (cB * cp + sA * sB * sp) - circleY * cA * sB;
          const y = circleX * (sB * cp - sA * cB * sp) + circleY * cA * cB;
          const z = 3.05 + cA * circleX * sp + circleY * sA;
          const invZ = 1 / z;

          const sx = Math.floor(cols * 0.5 + x * 44 * invZ);
          const sy = Math.floor(rows * 0.5 - y * 34 * invZ);

          if (sx >= 0 && sx < cols && sy >= 0 && sy < rows) {
            const idx = sy * cols + sx;
            if (invZ > (zbuf[idx] ?? -Infinity)) {
              zbuf[idx] = invZ;
              const rawLum =
                cp * ct * sB - cA * ct * sp - sA * st + cB * (cA * st - ct * sA * sp);
              lbuf[idx] = Math.max(0.24, Math.min(1, 0.38 + rawLum * 0.56));
            }
          }
        }
      }

      context.clearRect(0, 0, cols * cellW, rows * cellH);

      for (let r = 0; r < rows; r++) {
        for (let c = 0; c < cols; c++) {
          const lum = lbuf[r * cols + c];
          if (lum === undefined || lum < 0) continue;
          const color =
            lum > 0.89
              ? 'rgba(255, 90, 31, 0.48)'
              : `rgba(105, 91, 232, ${(0.34 + lum * 0.52).toFixed(2)})`;
          drawHalftoneCell(context, c * cellW, r * cellH, cellW, cellH, lum, color);
        }
      }
    });
  }, [reduce]);

  return <canvas ref={canvasRef} className="tq-ascii-torus-bg" aria-hidden="true" />;
}
