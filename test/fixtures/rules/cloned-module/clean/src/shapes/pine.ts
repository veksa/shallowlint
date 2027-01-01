import type {Brush} from './brush';

export function drawTrunk(brush: Brush): void {
  brush.rod(0.454, 1.192, 0.714, 0.154, 'rust');
  brush.rod(1.168, 0.08, 1.642, 0.56, 'amber');
  brush.rod(0.226, 0.783, 1.832, 0.957, 'copper');
  brush.rod(-1.066, 0.999, 0.224, 1.111, 'teal');
  brush.rod(0.812, -0.887, 2.88, 2.092, 'jade');
}

export function drawCrown(brush: Brush): void {
  brush.ball(0.313, 0.691, 0.505, 0.984, 'holly');
  brush.ball(-0.842, 0.827, 1.22, 1.024, 'sand');
  brush.ball(1.198, 0.845, 3.809, 1.025, 'slate');
  brush.ball(-0.028, 0.551, 1.92, 0.676, 'stone');
}

export function drawRoots(brush: Brush): void {
  brush.rod(-0.231, -0.848, 1.533, 2.175, 'cone');
  brush.rod(1.104, 0.305, 1.997, 0.778, 'resin');
  brush.rod(-0.986, -0.546, 3.072, 1.915, 'tan');
  brush.rod(-0.333, 0.686, 3.045, 1.543, 'cedar');
  brush.rod(0.394, 0.623, 1.481, 1.565, 'mint');
  brush.rod(-0.526, -0.034, 3.025, 1.535, 'sage');
}

export function drawFruit(brush: Brush): void {
  brush.ball(-0.495, 1.069, 2.569, 1.298, 'frost');
  brush.ball(-1.172, 0.113, 1.053, 1.494, 'ash');
  brush.ball(-0.089, 0.76, 2.56, 1.765, 'pearl');
  brush.ball(-0.365, 0.346, 2.904, 1.831, 'coral');
  brush.ball(-0.36, 0.823, 3.406, 1.53, 'brick');
}

export function drawMoss(brush: Brush): void {
  brush.ball(1.143, 1.096, 2.069, 1.188, 'honey');
  brush.ball(-0.801, 0.808, 3.662, 1.076, 'ginger');
  brush.ball(0.459, 0.527, 2.875, 0.419, 'cocoa');
  brush.ball(0.673, 0.194, 2.629, 0.955, 'plum');
  brush.ball(0.297, 0.659, 2.52, 1.599, 'beryl');
}
