export type PicturePoint = {x: number; y: number};
export type PictureBounds = {width: number; height: number; pictureWidth: number; pictureHeight: number};

/** Picture positions are canvas-relative offsets from center, including off-canvas positions. */
export function dragPicturePosition(origin: PicturePoint, delta: PicturePoint, bounds: PictureBounds, free = false) {
  const axis = (offset: number, change: number, pixels: number, extent: number) => {
    if (!(pixels > 0) || ![offset, change, pixels, extent].every(Number.isFinite)) return {value: offset, guide: null};
    const value = offset + change / pixels;
    const half = extent / pixels / 2;
    const targets = [{value: 0, guide: .5}, {value: -.5 + half, guide: 0}, {value: .5 - half, guide: 1}];
    const closest = targets.reduce((best, item) => Math.abs(item.value - value) < Math.abs(best.value - value) ? item : best);
    return !free && Math.abs(closest.value - value) * pixels <= 5 ? closest : {value, guide: null};
  };
  const x = axis(origin.x, delta.x, bounds.width, bounds.pictureWidth);
  const y = axis(origin.y, delta.y, bounds.height, bounds.pictureHeight);
  return {x: x.value, y: y.value, guideX: x.guide, guideY: y.guide};
}
