// World coordinates in tiles. Each angular bin stores the first opaque surface
// and the nearest narrow, partially transmitting obstacle in front of it.
export const samples = 8;
export const reach = 6.25;
export type Lamp = { x:number; y:number; placed?:boolean; mount?:boolean };
export const Block = { air:1, trunk:2, rock:3, wall:4 } as const;
export type Lookup = (x:number,y:number) => number;
const count = 256;
const cos = Float64Array.from({length:count}, (_,i)=>Math.cos(i*2*Math.PI/count));
const sin = Float64Array.from({length:count}, (_,i)=>Math.sin(i*2*Math.PI/count));
const clamp = (x:number) => Math.max(0,Math.min(1,x));

export class TorchLight {
  private wall = new Float32Array(count);
  private start = new Float32Array(count);
  private shade = new Float32Array(count);

  trace(lamp:Lamp, lookup:Lookup) {
    const {x,y} = lamp;
    this.shade.fill(0);
    this.wall.fill(Infinity);
    for (let i=0;i<count;i++) {
      const u=cos[i], v=sin[i];
      if (lamp.mount && v<0) {
        this.wall[i]=0;
        continue;
      }
      const sx=u<0?-1:1, sy=v<0?-1:1;
      const stepX=1/Math.abs(u), stepY=1/Math.abs(v);
      let tx=Math.floor(x), ty=Math.floor(y);
      let nextX=(sx>0?tx+1-x:x-tx)*stepX;
      let nextY=(sy>0?ty+1-y:y-ty)*stepY;
      // Cross actual grid boundaries, even for light carried between cell centres.
      while (Math.min(nextX,nextY)<reach) {
        const distance=Math.min(nextX,nextY);
        if (nextX<nextY) { tx+=sx; nextX+=stepX; }
        else { ty+=sy; nextY+=stepY; }
        const kind=lookup(tx,ty);
        if (kind===Block.air) continue;
        if (kind===Block.wall) {
          this.wall[i]=distance;
          break;
        }
        const dx=tx+.5-x, dy=ty+(kind === Block.trunk ? .69 : .5)-y;
        const across=Math.abs(dx*v-dy*u);
        const strength=kind===Block.trunk
          ? .67*clamp((.34-across)/.21)
          : .88*clamp((.5-across)/.18);
        if (strength>0 && this.shade[i]===0) {
          this.shade[i]=strength;
          this.start[i]=dx*u+dy*v;
        }
      }
    }
  }

  private ray(i:number,d:number) {
    i &= count-1;
    const lit=clamp((this.wall[i]+.48-d)/.44);
    return lit*(1-this.shade[i]*clamp((d-this.start[i])/.62));
  }

  intensity(dx:number,dy:number,radius:number) {
    const d=Math.sqrt(dx*dx+dy*dy);
    if (d>=radius) return 0;
    const a=Math.atan2(dy,dx)*count/(2*Math.PI);
    const i=Math.floor(a);
    // A small angular filter produces a wider penumbra far from the light.
    const center=this.ray(i,d)+this.ray(i+1,d);
    const left=this.ray(i-1,d), right=this.ray(i+2,d);
    const f=a-i;
    const visibility=(2*center+left+right+
      (1-f)*(this.ray(i-2,d)+left)+f*(right+this.ray(i+3,d)))/8;
    const t=d/radius;
    return visibility*(1-t*t*(3-2*t));
  }
}

// Add visible light before compositing the darkness and tint once.
// A blocked lamp can never darken a pixel reached by another one.
export function addLight(data:Uint8ClampedArray, width:number, left:number, top:number,
  lamp:Lamp, light:TorchLight, radius:number) {
  const cx=(lamp.x-left)*samples-.5, cy=(lamp.y-top)*samples-.5;
  const r=Math.ceil(radius*samples);
  const x0=Math.max(0,Math.floor(cx)-r), x1=Math.min(width,cx+r+1);
  const y1=Math.min(data.length/(width*4),cy+r+1);
  for (let y=Math.max(0,Math.floor(cy)-r);y<y1;y++) {
    for (let x=x0;x<x1;x++) {
      const index=4*(y*width+x)+3;
      if (data[index]===255) continue;
      data[index]+=Math.round(255*light.intensity((x-cx)/samples,(y-cy)/samples,radius));
    }
  }
}
