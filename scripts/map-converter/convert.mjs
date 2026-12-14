import { readFileSync, writeFileSync } from 'node:fs';
import { MudletMapReader } from 'mudlet-map-binary-reader';
import { normalize } from './normalize.mjs';
const [source, target] = process.argv.slice(2);
if (!source || !target) throw Error('Usage: node convert.mjs source.dat target.json');
const map = MudletMapReader.readBuffer(readFileSync(source));
const normalized = normalize(map);
writeFileSync(target, JSON.stringify(normalized), {mode:0o600, flag:'wx'});
console.log(`Converted ${normalized.rooms.length} rooms`);
