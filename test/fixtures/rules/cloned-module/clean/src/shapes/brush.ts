export interface Brush {
  ball(x: number, y: number, z: number, size: number, tone: string): void;
  rod(x: number, y: number, z: number, length: number, tone: string): void;
}
