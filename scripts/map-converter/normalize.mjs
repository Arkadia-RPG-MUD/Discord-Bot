// Adapter from Delwing's documented canonical MudletMap to Arkadia radar.
const integer = (v, label) => {if (!Number.isSafeInteger(v)) throw Error('Invalid '+label); return v;};
const entries = obj => obj instanceof Map ? [...obj.entries()] : Object.entries(obj ?? {});
const directions=['north','northeast','east','southeast','south','southwest','west','northwest','up','down','in','out'];
export function normalize(map) {
  const membership=new Map(), names=new Map(entries(map.areaNames).map(([id,name])=>[Number(id),String(name)]));
  for(const [id,value] of entries(map.areas)){
    const area=integer(Number(id),'area id');
    if(!names.has(area))names.set(area,String(value.name??`Area ${area}`));
    if(value.rooms!=null && typeof value.rooms[Symbol.iterator]==='function'){
      for(const r of value.rooms){const room=integer(Number(r),'area member');if(membership.has(room)&&membership.get(room)!==area)throw Error('Room belongs to multiple areas');membership.set(room,area);}
    }
  }
  const rooms=[];
  for(const [key,r] of entries(map.rooms)){
    const id=integer(Number(key),'room id');
    const area=integer(membership.get(id)??r.area??r.areaId,'room area');
    const exits=new Set();
    for(const dir of directions){if(Number.isSafeInteger(r[dir])&&r[dir]>0)exits.add(r[dir]);}
    for(const [,dest] of entries(r.mSpecialExits)){if(Number.isSafeInteger(dest)&&dest>0)exits.add(dest);}
    if(id<=0)throw Error('Non-positive room ID');
    if(!names.has(area))names.set(area,`Area ${area}`);
    rooms.push({id,area,x:integer(r.x,'x'),y:integer(r.y,'y'),z:integer(r.z,'z'),name:String(r.name??''),exits:[...exits]});
  }
  if(!rooms.length)throw Error('Map contains no rooms');
  return {areas:[...names].map(([id,name])=>({id:integer(id,'area id'),name})),rooms};
}
