import {test} from 'node:test';
import assert from 'node:assert/strict';
import {normalize} from './normalize.mjs';
test('canonical room data, area membership and special exits',()=>{
 const m=normalize({areaNames:{1:'Test'},areas:{1:{rooms:[10,11]}},rooms:{10:{x:1,y:-2,z:0,name:'A',north:11,south:-1,mSpecialExits:{door:12}},11:{x:2,y:-2,z:0,name:'B'}}});
 assert.deepEqual(m.rooms[0],{id:10,area:1,x:1,y:-2,z:0,name:'A',exits:[11,12]});
 assert.equal(m.areas[0].name,'Test');
});
test('reject missing coordinate or empty map',()=>{
 assert.throws(()=>normalize({rooms:{}}));
 assert.throws(()=>normalize({rooms:{10:{area:1,x:0,y:0}}}));
});
