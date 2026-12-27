import test from 'node:test';
import assert from 'node:assert/strict';
import { addLight, Block, samples, TorchLight, type Lamp } from '../src/game/visual/torchLight';
import { AvatarPose } from '../src/game/visual/avatar';

const origin = {x:.5,y:.5};

test('walls stop light in every quadrant, including touching corners', () => {
  const field = new TorchLight();
  for (const a of [-1,1]) for (const b of [-1,1]) {
    field.trace(origin,(x,y)=>x===a && y===0 || x===0 && y===b ? Block.wall : Block.air);
    assert.ok(field.intensity(.6*a,0,6)>0);
    assert.equal(field.intensity(4*a,0,6),0);
    assert.equal(field.intensity(0,4*b,6),0);
    assert.equal(field.intensity(a,b,6),0);
    assert.ok(field.intensity(-a,-b,6)>0);
  }
  field.trace({...origin,mount:true},()=>Block.air);
  assert.equal(field.intensity(0,-1,6),0);
  assert.ok(field.intensity(0,1,6)>.8);
});

test('partial tree shade has a soft edge that moves within a single tile', () => {
  const field = new TorchLight();
  const tree = (x:number,y:number)=>x===-1 && y===-1 ? Block.trunk : Block.air;
  const sample=(y:number) => {
    field.trace({x:-2.5,y},tree);
    return field.intensity(3.5, -.31-y, 6);
  };
  const dark=sample(-.31), mid=sample(-.81), bright=sample(-.99);
  assert.ok(dark>0 && dark<mid && mid<bright);
  assert.equal(field.intensity(6,0,6),0);
  assert.equal(field.intensity(0,0,6),1);
});

test('light fills the other shadow regardless of order, including offscreen sources', () => {
  const width=5*samples;
  const a={x:-.5,y:2.5}, b={x:3.5,y:2.5};
  const render=(lamps:Lamp[])=>{
    const data=new Uint8ClampedArray(width*width*4);
    const field=new TorchLight();
    for (const lamp of lamps) {
      field.trace(lamp,(x,y)=>x===1 && y===2 ? Block.wall : Block.air);
      addLight(data,width,0,0,lamp,field,6);
    }
    return data;
  };
  const left=render([a]), right=render([b]), both=render([a,b]);
  assert.deepEqual(both,render([b,a]));
  let filled=false, added=false;
  for(let i=3;i<both.length;i+=4) {
    assert.equal(both[i],Math.min(255,left[i]+right[i]));
    if (!left[i] && both[i]>220) filled=true;
    if (both[i]>Math.max(left[i],right[i])) added=true;
  }
  assert.ok(filled && added);
  assert.deepEqual(render(Array(100).fill(b)),render(Array(101).fill(b)));
});

test('a swimming avatar keeps the torch and the same waterline with padded artwork', () => {
  let crop=0;
  const sprite={
    x:16,y:16,visible:true,frame:{height:16,width:16},texture:{key:''},
    scene:{textures:{exists:()=>true},add:{image:()=>({
      setDisplaySize(){return this}, setAlpha(){return this}, setPosition(){return this}, setDepth(){return this}, setVisible(){return this},
    })}},
    setTexture(key:string) {
      this.texture.key=key;
      const side=key.includes('torch') ? 40 : 16;
      this.frame={width:side,height:side};
    },
    setCrop(_x:number,_y:number,_w:number,h:number){crop=h},
    once(){},setPosition(){return this},setDepth(){},setFlipX(){},setDisplaySize(){},
  };
  const pose=new AvatarPose(sprite as never,32);
  const swim={inWater:true,clipBottom:true};
  pose.mainHand='torch';
  pose.update(swim);
  assert.match(sprite.texture.key,/torch/);
  assert.equal(crop-12,13);
  pose.mainHand='wood-axe';
  pose.update(swim);
  assert.doesNotMatch(sprite.texture.key,/wood-axe/);
  assert.equal(crop,13);
});
