import type {Brush} from './brush';

// Two shapes drawn by numbers: the calls are the same, and everything they say is not. Not copies.
export function drawTrunk(brush: Brush): void {
  brush.rod(0.295, 0.58, 3.122, 2.076, 'umber');
  brush.rod(0.576, 1.014, 0.21, 1.051, 'sepia');
  brush.rod(1.064, 0.358, 3.523, 0.293, 'bark');
  brush.rod(-0.074, -0.608, 2.166, 1.284, 'moss');
}

export function drawCrown(brush: Brush): void {
  brush.ball(-1.169, -0.68, 1.162, 2.02, 'fern');
  brush.ball(0.638, -0.817, 3.129, 0.348, 'leaf');
  brush.ball(0.282, -0.896, 0.107, 1.924, 'loam');
  brush.ball(-0.697, -0.683, 3.833, 1.926, 'peat');
  brush.ball(-0.506, 1.108, 2.149, 1.507, 'clay');
}

export function drawRoots(brush: Brush): void {
  brush.rod(-0.709, 1.058, 2.724, 2.128, 'acorn');
  brush.rod(0.945, -0.483, 1.473, 0.407, 'hazel');
  brush.rod(-0.85, -1.044, 1.245, 1.347, 'straw');
  brush.rod(-1.192, 0.427, 1.384, 0.716, 'walnut');
  brush.rod(0.764, -0.046, 1.3, 1.085, 'olive');
}

export function drawFruit(brush: Brush): void {
  brush.ball(0.491, -1.063, 3.805, 0.099, 'lichen');
  brush.ball(0.6, 0.828, 0.169, 1.744, 'ivy');
  brush.ball(-0.321, 0.188, 0.134, 0.15, 'bronze');
  brush.ball(-0.766, 1.092, 0.847, 1.675, 'khaki');
  brush.ball(1.031, 1.061, 1.409, 0.813, 'ochre');
  brush.ball(0.059, 0.661, 0.511, 1.659, 'sienna');
}

export function drawMoss(brush: Brush): void {
  brush.ball(0.713, 0.863, 0.239, 2.083, 'russet');
  brush.ball(-0.981, -0.382, 2.421, 2.024, 'drab');
  brush.ball(-0.384, 1.018, 2.172, 0.722, 'flax');
  brush.ball(-0.44, -0.774, 0.397, 0.37, 'wheat');
}
