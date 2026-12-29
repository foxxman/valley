import type Phaser from 'phaser';
import type { RoofLayer } from '../roof/RoofLayer';
import type { ChunkWorld } from '../world/chunkWorld';
import { openWater } from '../world/bridge';
import { isFurnishing, blocksMovement } from '../world/features';
import { addLight, Block, reach, samples, TorchLight, type Lamp, type Lookup } from './torchLight';
import { lighting, type Sky } from './sky';
import { heldItem } from './heldItems';
import { pixels } from './pixels';

type Carrier = {sprite: {x:number; y:number}; pose: {mainHand:string}};

type Context = CanvasRenderingContext2D;
type Light = ReturnType<typeof lighting>;
const key = 'weather-overlay';
const tile = 16; // Native art resolution.
const torch = heldItem('torch')!;

export class Atmosphere {
  private readonly field = new TorchLight();
  private readonly buffer = document.createElement('canvas').getContext('2d')!;
  private lightMap?: ImageData;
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

  get worldTick() { return Math.max(0,performance.now()+this.offset); }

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
    const padding = 2*Math.ceil(reach);
    const stride = cols+2*padding;
    const mask = new Uint8Array(stride*(rows+2*padding));
    const blocked = (x:number,y:number) => {
      const i = (y-top+padding)*stride+x-left+padding;
      if (!mask[i]) {
        const feature = world.featureAt(x,y);
        if (roof?.hiddenAt(x,y)) mask[i] = Block.wall;
        else if (world.hasTreeAt(x,y) || feature==='wood-post') mask[i] = Block.trunk;
        else if (world.getTileAt(x,y)==='stone' || feature==='chest' || feature==='workbench' || (feature!=='window' && isFurnishing(feature))) mask[i] = Block.rock;
        else mask[i] = blocksMovement(feature) ? Block.wall : Block.air;
      }
      return mask[i];
    };
    c.save();
    c.translate(-left*tile,-top*tile);
    for (let y=top-6;y<top+rows+6;y++) for (let x=left-6;x<left+cols+6;x++) {
      const source = world.featureAt(x,y);
      const fire = source === 'stove' || source === 'campfire';
      if (fire && !world.rubbleAt(x,y) && !roof?.hiddenAt(x,y)) lamps.push({x:x+.5,y:y+.5,placed:false,mount:false});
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
          roof?.hiddenAt(tx,ty)) return;
      lamps.push({x,y});
    };
    carry(player);
    for (const avatar of remotes) carry(avatar);
    if (lamps.length) this.illuminate(c,lamps,tick,blocked,left,top,cols,rows);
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

  private illuminate(c:Context, lamps:Lamp[], tick:number, blocked:Lookup,
    left:number, top:number, cols:number, rows:number) {
    const buffer=this.buffer;
    if (!this.lightMap || this.lightMap.width!==cols*samples || this.lightMap.height!==rows*samples) {
      buffer.canvas.width=cols*samples;
      buffer.canvas.height=rows*samples;
      this.lightMap=buffer.createImageData(cols*samples,rows*samples);
      const data=this.lightMap.data;
      for (let i=0;i<data.length;i+=4) {
        data[i]=255;
        data[i+1]=172;
        data[i+2]=64;
      }
    }
    const {data,width}=this.lightMap;
    for (let i=3;i<data.length;i+=4) data[i]=0;
    for (const lamp of lamps) {
      this.field.trace(lamp,blocked);
      const radius=6+.12*Math.sin(tick/112+lamp.x)+.06*Math.cos(tick/76+lamp.y);
      addLight(data,width,left,top,lamp,this.field,radius);
    }
    buffer.putImageData(this.lightMap,0,0);
    c.save();
    c.imageSmoothingEnabled=true;
    c.globalCompositeOperation='destination-out';
    c.drawImage(buffer.canvas,left*tile,top*tile,cols*tile,rows*tile);
    c.globalCompositeOperation='source-over';
    c.globalAlpha=.26;
    c.drawImage(buffer.canvas,left*tile,top*tile,cols*tile,rows*tile);
    c.restore();
  }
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
