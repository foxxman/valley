import type Phaser from 'phaser';
import type { RoofLayer } from '../roof/RoofLayer';
import type { ChunkWorld } from '../world/chunkWorld';
import { openWater } from '../world/bridge';
import { blocksMovement } from '../world/features';
import { lighting, reaches, type Sky } from './sky';
import { heldItem } from './heldItems';
import { pixels } from './pixels';

type Carrier = {sprite: {x:number; y:number}; pose: {mainHand:string}};
type Lamp = {x:number; y:number; placed?:boolean; mount?:boolean};
type Context = CanvasRenderingContext2D;
type Light = ReturnType<typeof lighting>;
const key = 'weather-overlay';
const tile = 16; // Native art resolution.
const torch = heldItem('torch')!;

export class Atmosphere {
  private readonly texture: Phaser.Textures.CanvasTexture;
  private readonly image: Phaser.GameObjects.Image;
  private readonly clock: Phaser.GameObjects.Text;
  private readonly icon: Phaser.GameObjects.Graphics;
  private sky: Sky = {kind:'clouds',previous:'clouds',since:0};
  private offset = -performance.now();
  private next = 0;
  private lastLabel = '';

  constructor(private scene: Phaser.Scene, private world: ChunkWorld, private size: number) {
    this.texture = scene.textures.createCanvas(key, 16, 16)!;
    this.image = scene.add.image(0,0,key).setOrigin(0).setScale(size/tile).setDepth(17);
    this.clock = scene.add.text(0,192,'', {
      fontFamily:'"Pixelify Sans", monospace', fontSize:'13px', color:'#fff4ce',
      backgroundColor:'#0b1020e6', fixedWidth:150, padding:{left:39,top:5,bottom:5},
    }).setOrigin(1,0).setScrollFactor(0).setDepth(200);
    this.icon = scene.add.graphics().setDepth(201).setScrollFactor(0);
  }

  sync(tick:number, sky:Sky) {
    this.offset = tick - performance.now();
    this.sky = sky;
  }

  destroy() {
    this.image.destroy();
    this.scene.textures.remove(key);
    this.clock.destroy();
    this.icon.destroy();
  }

  private hud(width:number, light:Light, tick:number) {
    const label = light.time + ' День ' + light.day + '\n' + light.label;
    if (this.lastLabel !== label) {
      this.clock.setText(label);
      this.lastLabel = label;
    }
    this.clock.setX(width-12);
    const g = this.icon.clear().setPosition(width-155,201);
    const night = light.sun < .45;
    g.fillStyle(night ? 0xd7ecff : 0xffc450);
    g.fillRect(4,0,8,16).fillRect(2,2,12,12).fillRect(0,4,16,8);
    if (night) g.fillStyle(0x10192c).fillRect(5+Math.round(light.moon*10),0,10,12);
    if (light.cloud > .04) {
      const x = 5 + Math.round(Math.sin(tick/800));
      g.fillStyle(0x9cbed4).fillRect(x,12,20,6).fillRect(x+4,8,12,6);
      g.fillStyle(0xdfe8ed).fillRect(x+5,8,8,3).fillRect(x,12,6,2);
      if (light.rain) for (let i=0;i<3;i++) g.fillStyle(0x80cdff).fillRect(x+3+i*6,19+(i+Math.floor(tick/150))%3,2,3);
      if (light.fog) g.fillRect(0,20,20,2).fillRect(5,24,18,2);
    }
  }

  update(player:Carrier, remotes:Iterable<Carrier>, roof:RoofLayer|null) {
    const now = performance.now();
    if (now < this.next) return;
    this.next = now + 45;
    const tick = Math.max(0,now+this.offset);
    const light = lighting(tick,this.sky);
    const {width,height,scrollX,scrollY} = this.scene.cameras.main;
    this.hud(width,light,tick);
    const cols = Math.ceil(width/this.size)+4, rows = Math.ceil(height/this.size)+4;
    const left = Math.floor(scrollX/this.size)-2, top = Math.floor(scrollY/this.size)-2;
    const w=cols*tile, h=rows*tile;
    if (this.texture.width!==w || this.texture.height!==h) {
      this.texture.setSize(w,h);
      this.image.setSizeToFrame();
    }
    this.image.setPosition(left*this.size,top*this.size);
    const c = this.texture.context;
    c.clearRect(0,0,w,h);
    const wash = (color:string, opacity:number) => {
      if (opacity<=0) return;
      c.globalAlpha=opacity;
      c.fillStyle=color;
      c.fillRect(0,0,w,h);
      c.globalAlpha=1;
    };
    wash('#ff9146',light.gold*.29);
    wash('#28385b',light.cloud);
    wash('#07112e',light.darkness);
    const lamps:Lamp[] = [];
    const world=this.world;
    const inside = (x:number,y:number) => world.roofAt(x,y) && !roof?.hiddenAt(x,y);
    // Rays from nearby torches revisit the same cells hundreds of times.
    const mask = new Uint8Array((cols+24)*(rows+24));
    const blocked = (x:number,y:number) => {
      const i = (y-top+12)*(cols+24)+x-left+12;
      if (!mask[i]) mask[i] = blocksMovement(world.featureAt(x,y)) ||
        world.hasTreeAt(x,y) || world.getTileAt(x,y)==='stone' || roof?.hiddenAt(x,y) ? 2 : 1;
      return mask[i] === 2;
    };
    c.save();
    c.translate(-left*tile,-top*tile);
    for (let y=top-6;y<top+rows+6;y++) for (let x=left-6;x<left+cols+6;x++) {
      if (world.torchAt(x,y) && !world.rubbleAt(x,y)) {
        const mount = !!world.featureAt(x,y);
        if (!roof?.hiddenAt(x,y) && !roof?.hiddenAt(x,y+Number(mount))) lamps.push({x:x+.5,y:y+.5,placed:true,mount});
      }
      if (x<left || x>=left+cols || y<top || y>=top+rows) continue;
      if (inside(x,y)) {
        c.fillStyle='rgba(16,14,32,.32)';
        c.fillRect(x*tile,y*tile,tile,tile);
        continue;
      }
      if (light.wet) {
        c.fillStyle='rgba(7,37,54,'+light.wet*.24+')';
        c.fillRect(x*tile,y*tile,tile,tile);
      }
      if (light.sun && light.cloud) {
        const shade = Math.sin(x*.22+tick/9400)+Math.cos(y*.27+x*.13+tick/7100);
        c.fillStyle='rgba(33,44,66,'+Math.max(0,shade)*light.sun*Math.min(light.cloud,.07)+')';
        c.fillRect(x*tile,y*tile,tile,tile);
      }
    }
    const carry = ({sprite,pose}:Carrier) => {
      if (pose.mainHand!=='torch') return;
      const x=sprite.x/this.size, y=sprite.y/this.size;
      const tx=Math.floor(x), ty=Math.floor(y);
      if (x<left-6 || x>left+cols+6 || y<top-6 || y>top+rows+6 ||
          roof?.hiddenAt(tx,ty) || openWater(world,tx,ty)) return;
      lamps.push({x,y});
    };
    carry(player);
    for (const avatar of remotes) carry(avatar);
    for (const lamp of lamps) illuminate(c,lamp,tick,blocked);
    for (const lamp of lamps) if (lamp.placed) {
      const x=lamp.x*tile-4, y=lamp.y*tile-8;
      pixels(c,torch.palette,torch.rows,x,y);
      if (Math.sin(tick/95+x)>0) {
        c.fillStyle='#ffbe30';
        c.fillRect(x+3,y-1,1,2);
      }
    }
    if (light.rain>0) rain(c,left,top,cols,rows,tick,light.rain,world,inside);
    c.restore();
    if (light.fog>0) {
      const x=(player.sprite.x/this.size-left)*tile,y=(player.sprite.y/this.size-top)*tile;
      const mist=c.createRadialGradient(x,y,28,x,y,240+20*Math.sin(tick/4000));
      mist.addColorStop(0,'transparent');
      mist.addColorStop(1,'rgb('+[83+128*light.sun,97+128*light.sun,122+97*light.sun].join(',')+')');
      c.globalAlpha=light.fog*.75;
      c.fillStyle=mist;
      c.fillRect(0,0,w,h);
      c.globalAlpha=1;
    }
    wash('#d9eaff',light.flash*.5);
    this.texture.refresh();
  }
}

function illuminate(c:Context,lamp:Lamp,tick:number,blocked:(x:number,y:number)=>boolean) {
  const tx=Math.floor(lamp.x),ty=Math.floor(lamp.y);
  const x=lamp.x*tile,y=lamp.y*tile;
  const radius=tile*6+Math.sin(tick/112+x)*2+Math.cos(tick/76+y);
  c.save();
  c.beginPath();
  for (let j=lamp.mount?0:-6;j<=6;j++) for (let i=-6;i<=6;i++) {
    if (i*i+j*j<=49 && reaches(tx,ty,i,j,blocked)) c.rect((tx+i)*tile,(ty+j)*tile,tile,tile);
  }
  c.clip();
  const glow=c.createRadialGradient(x,y,0,x,y,radius);
  glow.addColorStop(0,'#fff');
  glow.addColorStop(.45,'rgba(255,255,255,.68)');
  glow.addColorStop(1,'transparent');
  c.globalCompositeOperation='destination-out';
  c.fillStyle=glow;
  c.fillRect(x-radius,y-radius,radius*2,radius*2);
  c.globalCompositeOperation='source-over';
  const warm=c.createRadialGradient(x,y,0,x,y,radius);
  warm.addColorStop(0,'rgba(255,205,86,.39)');
  warm.addColorStop(.6,'rgba(255,141,36,.13)');
  warm.addColorStop(1,'rgba(255,141,36,0)');
  c.fillStyle=warm;
  c.fillRect(x-radius,y-radius,radius*2,radius*2);
  c.restore();
}

function rain(c:Context,left:number,top:number,cols:number,rows:number,tick:number,strength:number,
  world:ChunkWorld,inside:(x:number,y:number)=>unknown) {
  c.fillStyle='rgba(187,222,255,.64)';
  c.strokeStyle='rgba(185,219,247,.6)';
  for (let j=top;j<top+rows;j++) for (let i=left;i<left+cols;i++) {
    const seed=(Math.imul(i,73856093)^Math.imul(j,19349663))>>>0;
    if (seed%1000>strength*540 || inside(i,j)) continue;
    const t=(tick+seed%1139)%640;
    const x=i*tile+3+(seed>>10&7), y=j*tile+11;
    if (t<160) c.fillRect(x,y-11+Math.floor(t/16),1,5);
    else if (t<340 && openWater(world,i,j)) {
      c.beginPath();
      c.ellipse(x,y,1+(t-160)/42,1+(t-160)/100,0,0,Math.PI*2);
      c.stroke();
    } else if (t<235) {
      c.fillRect(x-2,y,1,1);
      c.fillRect(x+2,y-1,1,1);
    }
  }
}
