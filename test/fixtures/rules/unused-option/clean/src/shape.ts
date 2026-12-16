export interface Shape {
    area(scale?: number): number;
}

// The interface sets the signature, not the class.
export class Square implements Shape {
    constructor(private readonly side: number) {}

    area(scale = 1): number {
        return this.side * this.side * scale;
    }
}

export const total = (shapes: Shape[]): number => shapes.reduce((sum, shape) => sum + shape.area(), 0);
