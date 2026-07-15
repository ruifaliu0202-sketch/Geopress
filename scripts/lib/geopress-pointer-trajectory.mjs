import { sampleRange } from './geopress-browser-motor-profile.mjs';

export function planPointerTrajectory({ start, targetBox, motorProfile, random = Math.random } = {}) {
  const origin = validPoint(start, 'start');
  const box = validBox(targetBox);
  const profile = validProfile(motorProfile);
  const target = sampleTargetPoint(box, profile.accuracy, random);
  const dx = target.x - origin.x;
  const dy = target.y - origin.y;
  const distance = Math.hypot(dx, dy);
  const effectiveTargetWidth = effectiveWidth(box, dx, dy);
  const difficulty = Math.log2(1 + distance / effectiveTargetWidth);
  const durationMs = clamp(
    (profile.durationInterceptMs + profile.durationSlopeMs * difficulty) / profile.speedFactor,
    profile.minimumMoveMs,
    profile.maximumMoveMs,
  );
  const curvatureLimit = Math.min(90, distance * profile.curveScale) * profile.curveFactor;
  const curvaturePx = sampleRange(random, -curvatureLimit, curvatureLimit);
  const correctionApplied = distance > 80 && random() < profile.correctionProbability;

  let points;
  if (correctionApplied) {
    const direction = distance > 0 ? { x: dx / distance, y: dy / distance } : { x: 1, y: 0 };
    const perpendicular = { x: -direction.y, y: direction.x };
    const overshoot = sampleRange(random, 2, Math.min(9, Math.max(3, effectiveTargetWidth * 0.12)));
    const lateral = sampleRange(random, -2.5, 2.5);
    const correctionStart = {
      x: target.x + direction.x * overshoot + perpendicular.x * lateral,
      y: target.y + direction.y * overshoot + perpendicular.y * lateral,
    };
    const mainDuration = durationMs * 0.86;
    const correctionDuration = durationMs - mainDuration;
    const main = minimumJerkSegment(origin, correctionStart, mainDuration, profile.frameIntervalMs, curvaturePx);
    const correction = minimumJerkSegment(correctionStart, target, correctionDuration, profile.frameIntervalMs, -curvaturePx * 0.08);
    points = [...main, ...correction.slice(1).map((point) => ({ ...point, elapsedMs: point.elapsedMs + mainDuration }))];
  } else {
    points = minimumJerkSegment(origin, target, durationMs, profile.frameIntervalMs, curvaturePx);
  }

  const reportedDurationMs = round(durationMs, 3);
  points[points.length - 1] = Object.freeze({ x: target.x, y: target.y, elapsedMs: reportedDurationMs });
  return Object.freeze({
    points: Object.freeze(points.map((point) => Object.freeze(point))),
    target: Object.freeze(target),
    distance: round(distance, 3),
    effectiveTargetWidth: round(effectiveTargetWidth, 3),
    durationMs: reportedDurationMs,
    curvaturePx: round(curvaturePx, 3),
    correctionApplied,
  });
}

export function minimumJerkProgress(t) {
  const value = clamp(Number(t), 0, 1);
  return 10 * value ** 3 - 15 * value ** 4 + 6 * value ** 5;
}

export function effectiveWidth(box, dx, dy) {
  const target = validBox(box);
  const distance = Math.hypot(dx, dy);
  if (distance === 0) return Math.max(8, Math.min(target.width, target.height));
  const cosine = dx / distance;
  const sine = dy / distance;
  const denominator = Math.sqrt((cosine / target.width) ** 2 + (sine / target.height) ** 2);
  return Math.max(8, denominator > 0 ? 1 / denominator : Math.min(target.width, target.height));
}

function minimumJerkSegment(start, end, durationMs, frameIntervalMs, curvaturePx) {
  const duration = Math.max(1, durationMs);
  const steps = Math.max(2, Math.ceil(duration / Math.max(8, frameIntervalMs)));
  const dx = end.x - start.x;
  const dy = end.y - start.y;
  const distance = Math.hypot(dx, dy);
  const perpendicular = distance > 0 ? { x: -dy / distance, y: dx / distance } : { x: 0, y: 0 };
  const points = [];
  for (let index = 0; index <= steps; index += 1) {
    const t = index / steps;
    const progress = minimumJerkProgress(t);
    const curve = Math.sin(Math.PI * t) * curvaturePx;
    points.push({
      x: start.x + dx * progress + perpendicular.x * curve,
      y: start.y + dy * progress + perpendicular.y * curve,
      elapsedMs: duration * t,
    });
  }
  return points;
}

function sampleTargetPoint(box, accuracy, random) {
  const spreadFactor = clamp(0.34 - accuracy * 0.2, 0.12, 0.2);
  const halfWidth = box.width * spreadFactor;
  const halfHeight = box.height * spreadFactor;
  return {
    x: box.x + box.width / 2 + sampleRange(random, -halfWidth, halfWidth),
    y: box.y + box.height / 2 + sampleRange(random, -halfHeight, halfHeight),
  };
}

function validPoint(value, name) {
  if (!value || !Number.isFinite(value.x) || !Number.isFinite(value.y)) {
    throw new TypeError(`${name} requires finite x and y`);
  }
  return { x: Number(value.x), y: Number(value.y) };
}

function validBox(value) {
  if (!value || !Number.isFinite(value.x) || !Number.isFinite(value.y)
    || !Number.isFinite(value.width) || !Number.isFinite(value.height)
    || value.width <= 0 || value.height <= 0) {
    throw new TypeError('targetBox requires finite positive geometry');
  }
  return { x: Number(value.x), y: Number(value.y), width: Number(value.width), height: Number(value.height) };
}

function validProfile(value) {
  const required = [
    'durationInterceptMs', 'durationSlopeMs', 'speedFactor', 'minimumMoveMs', 'maximumMoveMs',
    'frameIntervalMs', 'accuracy', 'curveScale', 'curveFactor', 'correctionProbability',
  ];
  if (!value || required.some((key) => !Number.isFinite(value[key]))) {
    throw new TypeError('motorProfile is incomplete');
  }
  return value;
}

function clamp(value, minimum, maximum) {
  return Math.min(maximum, Math.max(minimum, value));
}

function round(value, digits) {
  const scale = 10 ** digits;
  return Math.round(value * scale) / scale;
}
