export interface Box {
  width: number;
  height: number;
}

export function fitRow(boxes: Box[], width: number, gap: number): Box[] {
  const ratio = boxes.reduce((sum, box) => sum + box.width / box.height, 0);
  const height = (width - gap * (boxes.length - 1)) / ratio;
  return boxes.map(box => ({width: Math.floor((box.width / box.height) * height), height: Math.floor(height)}));
}

export function splitRows(boxes: Box[], width: number, gap: number): Box[][] {
  const rows: Box[][] = [];
  let row: Box[] = [];
  for (const box of boxes) {
    row.push(box);
    if (row.length >= 3 || row.reduce((sum, item) => sum + item.width, 0) > width - gap) {
      rows.push(row);
      row = [];
    }
  }
  return row.length > 0 ? [...rows, row] : rows;
}
