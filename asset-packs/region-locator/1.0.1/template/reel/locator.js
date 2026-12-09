export const WIDTH = 1080;
export const HEIGHT = 1920;
export const FPS = 30;
export const DURATION = 5;

function text(value, max, field) {
  if (typeof value !== "string" || !value.trim() || Array.from(value.trim()).length > max || /[\r\n]/.test(value)) {
    throw new Error(field + "需为 1 至 " + max + " 个字符的单行文字");
  }
  return value.trim();
}

function point(value, field) {
  if (!Array.isArray(value) || value.length !== 2 ||
      !value.every(Number.isFinite) || Math.abs(value[0]) > 180 || Math.abs(value[1]) > 85) {
    throw new Error(field + "需使用 [经度, 纬度]，范围为 ±180°、±85°");
  }
  return value;
}

function place(value, field) {
  return {label: text(value?.label, 12, field + "名称"), position: point(value?.position, field + "坐标")};
}

function pathsOf(geometry) {
  const {type, coordinates} = geometry ?? {};
  switch (type) {
    case "Polygon": return [{area: true, paths: coordinates}];
    case "MultiPolygon": return coordinates.map(paths => ({area: true, paths}));
    case "LineString": return [{area: false, paths: [coordinates]}];
    case "MultiLineString": return [{area: false, paths: coordinates}];
    default: throw new Error("底图仅支持 Polygon、MultiPolygon、LineString 和 MultiLineString");
  }
}

export function buildMap(scene, basemap) {
  const target = place(scene?.target, "目标地点");
  if (!Array.isArray(scene?.references) || scene.references.length < 1 || scene.references.length > 4) {
    throw new Error("参照地点需包含一至四处");
  }
  const references = scene.references.map((value, i) => place(value, "参照地点 " + (i + 1)));
  const places = [target, ...references];
  if (new Set(places.map(value => value.label)).size !== places.length ||
      new Set(places.map(value => value.position.join(","))).size !== places.length) {
    throw new Error("目标和参照地点的名称及坐标必须各自唯一");
  }
  const source = text(scene.source_label, 52, "底图与标注来源");
  if (basemap?.type !== "FeatureCollection" || !Array.isArray(basemap.features) || basemap.features.length > 200) {
    throw new Error("底图需为最多 200 个要素的 GeoJSON FeatureCollection");
  }
  const regionFeatures = basemap.features.filter(feature => feature?.properties?.role === "region");
  if (regionFeatures.length !== 1) {
    throw new Error("底图需包含一项 properties.role 为 region 的边界");
  }
  const region = text(regionFeatures[0].properties.name, 16, "区域名称");
  const shapes = basemap.features.flatMap(feature => pathsOf(feature.geometry).map(shape => {
    const role = feature.properties?.role === "region" ? "region" : "reference";
    if (role === "region" && !shape.area) throw new Error("区域边界需为 Polygon 或 MultiPolygon");
    return {role, ...shape, paths: shape.paths.map(path => {
      if (!Array.isArray(path) || path.length < (shape.area ? 4 : 2)) throw new Error("底图路径的坐标不足");
      return path.map(coordinate => point(coordinate, "底图坐标"));
    })};
  }));
  const boundary = shapes.filter(shape => shape.role === "region").flatMap(shape => shape.paths.flat());
  if (!boundary.length) throw new Error("区域边界不能为空");
  let west = 180, east = -180, south = 85, north = -85;
  for (const [lon, lat] of boundary) {
    west = Math.min(west, lon);
    east = Math.max(east, lon);
    south = Math.min(south, lat);
    north = Math.max(north, lat);
  }
  if (east <= west || north <= south || east - west > 60 || north - south > 45) {
    throw new Error("请选择范围连续、未跨国际日期变更线的区域底图");
  }
  for (const {position: [lon, lat], label} of places) {
    if (lon < west || lon > east || lat < south || lat > north) {
      throw new Error(label + "超出底图覆盖范围");
    }
  }
  const aspect = Math.cos((north + south) * Math.PI / 360);
  const scale = Math.min(760 / ((east - west) * aspect), 1080 / (north - south));
  const project = ([lon, lat]) => [540 + (lon - (east + west) / 2) * aspect * scale,
    950 + ((north + south) / 2 - lat) * scale];
  return {region, source, target, references, shapes, project};
}
