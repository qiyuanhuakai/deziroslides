// CSS-compatible affine 3D matrix. Column,row names match DOMMatrix; no
// DOM, canvas, native handles or mutable global transforms enter a frame.
export class Affine {
  m11 = 1;
  m21 = 0;
  m31 = 0;
  m41 = 0;
  m12 = 0;
  m22 = 1;
  m32 = 0;
  m42 = 0;
  m13 = 0;
  m23 = 0;
  m33 = 1;
  m43 = 0;
  static fromMatrix(m: Affine) {
    return Object.assign(new Affine(), m);
  }
  translateSelf(x = 0, y = 0, z = 0) {
    this.m41 += this.m11 * x + this.m21 * y + this.m31 * z;
    this.m42 += this.m12 * x + this.m22 * y + this.m32 * z;
    this.m43 += this.m13 * x + this.m23 * y + this.m33 * z;
    return this;
  }
  scaleSelf(x: number, y = x, z = 1) {
    this.m11 *= x;
    this.m12 *= x;
    this.m13 *= x;
    this.m21 *= y;
    this.m22 *= y;
    this.m23 *= y;
    this.m31 *= z;
    this.m32 *= z;
    this.m33 *= z;
    return this;
  }
  multiply(b: Affine) {
    const c = new Affine();
    c.m11 = this.m11 * b.m11 + this.m21 * b.m12 + this.m31 * b.m13;
    c.m12 = this.m12 * b.m11 + this.m22 * b.m12 + this.m32 * b.m13;
    c.m13 = this.m13 * b.m11 + this.m23 * b.m12 + this.m33 * b.m13;
    c.m21 = this.m11 * b.m21 + this.m21 * b.m22 + this.m31 * b.m23;
    c.m22 = this.m12 * b.m21 + this.m22 * b.m22 + this.m32 * b.m23;
    c.m23 = this.m13 * b.m21 + this.m23 * b.m22 + this.m33 * b.m23;
    c.m31 = this.m11 * b.m31 + this.m21 * b.m32 + this.m31 * b.m33;
    c.m32 = this.m12 * b.m31 + this.m22 * b.m32 + this.m32 * b.m33;
    c.m33 = this.m13 * b.m31 + this.m23 * b.m32 + this.m33 * b.m33;
    const p = this.transformPoint({ x: b.m41, y: b.m42, z: b.m43 });
    c.m41 = p.x;
    c.m42 = p.y;
    c.m43 = p.z;
    return c;
  }
  multiplySelf(b: Affine) {
    return Object.assign(this, this.multiply(b));
  }
  rotateSelf(x = 0, y = 0, z = 0): this {
    const d = Math.PI / 180;
    const cx = Math.cos(d * x),
      sx = Math.sin(d * x),
      cy = Math.cos(d * y),
      sy = Math.sin(d * y),
      cz = Math.cos(d * z),
      sz = Math.sin(d * z);
    const m = new Affine();
    m.m11 = cz * cy;
    m.m21 = cz * sy * sx - sz * cx;
    m.m31 = cz * sy * cx + sz * sx;
    m.m12 = sz * cy;
    m.m22 = sz * sy * sx + cz * cx;
    m.m32 = sz * sy * cx - cz * sx;
    m.m13 = -sy;
    m.m23 = cy * sx;
    m.m33 = cy * cx;
    return this.multiplySelf(m);
  }
  transformPoint({
    x = 0,
    y = 0,
    z = 0,
  }: {
    x?: number;
    y?: number;
    z?: number;
  }) {
    return {
      x: this.m11 * x + this.m21 * y + this.m31 * z + this.m41,
      y: this.m12 * x + this.m22 * y + this.m32 * z + this.m42,
      z: this.m13 * x + this.m23 * y + this.m33 * z + this.m43,
    };
  }
  // All scene ancestors use a uniform scale and orthogonal rotations.
  localPoint(x: number, y: number, z: number) {
    x -= this.m41;
    y -= this.m42;
    z -= this.m43;
    const scale2 = Math.max(
      1e-12,
      this.m11 ** 2 + this.m12 ** 2 + this.m13 ** 2,
    );
    return [
      (this.m11 * x + this.m12 * y + this.m13 * z) / scale2,
      (this.m21 * x + this.m22 * y + this.m23 * z) / scale2,
      (this.m31 * x + this.m32 * y + this.m33 * z) / scale2,
    ];
  }
}
