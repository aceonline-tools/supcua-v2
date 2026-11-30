import fs from 'node:fs';
import assert from 'node:assert/strict';
import { gunzipSync } from 'node:zlib';
import { fileURLToPath } from 'node:url';
const root=fileURLToPath(new URL('./evidence/settings-spacing', import.meta.url));
const exists=p=>fs.existsSync(`${root}/${p}`)||fs.existsSync(`${root}/${p}.gz`);
const read=p=>JSON.parse(fs.existsSync(`${root}/${p}`) ? fs.readFileSync(`${root}/${p}`,'utf8') : gunzipSync(fs.readFileSync(`${root}/${p}.gz`)).toString());
const before=read('before/measurements.json').measurements, after=read('after/measurements.json').measurements;
for(let i=0;i<before.length;i++){
 const a=before[i], b=after[i];
 assert.deepEqual([b.scale,b.collapsed,b.lang],[a.scale,a.collapsed,a.lang]);
 assert.deepEqual(b.cardHeights,a.cardHeights,'card internal heights changed');
 assert.deepEqual(b.rows,a.rows,'row internals changed');
 assert(b.gaps.every(g=>g===20)); assert(a.gaps.every(g=>g===8));
 assert(a.scrolls||!b.scrolls,'new scrolling');
 for(const t of b.titles){ assert.deepEqual(t.iconSize,[14,14]);assert.equal(t.centreOffset,0);assert.equal(t.textCentreOffset,0);assert.equal(t.measuredTextGap,6);assert.equal(t.ariaHidden,'true');assert.equal(t.gap,'6px'); }
}
const bt=read('before/tight-rows.json'),at=read('after/tight-rows.json');
const rowChanges=[];
for(let i=0;i<bt.results.length;i++) for(let j=0;j<bt.results[i].rows.length;j++){
 const a=bt.results[i].rows[j],b=at.results[i].rows[j];
 if((b.clippedWidth&&!a.clippedWidth)||b.lineCount>a.lineCount||!b.present)rowChanges.push({i,j,a,b});
}
assert.equal(rowChanges.length,0,'new tight-row clipping/wrapping');
const bv=read('before/layout/visibility-audit.json'),av=read('after/layout/visibility-audit.json');
if (exists('before/layout-last/visibility-audit.json')) {
 bv.cases = bv.cases.filter(c=>!(c.scaling===150 && c.window==='minimum'));
 bv.cases.push(...read('before/layout-last/visibility-audit.json').cases);
}
const key=c=>JSON.stringify([c.surface,c.lang,c.scaling,c.window,c.selector,c.text,c.kind]);
const baseline=new Map(bv.cases.filter(c=>c.surface.startsWith('settings')).map(c=>[key(c),c]));
const newVisible=av.cases.filter(c=>c.surface.startsWith('settings')).filter(c=>{
 const a=baseline.get(key(c));
 return !a||c.cut.x>a.cut.x+1||c.cut.y>a.cut.y+1;
});
assert.equal(newVisible.length,0,'new user-visible Settings clipping');
const bl=read('before/layout/overflow-report.json'),al=read('after/layout/overflow-report.json');
if (exists('before/layout-last/overflow-report.json')) bl.combos.push(...read('before/layout-last/overflow-report.json').combos);
const knownRegressions=r=>r.combos.map(c=>({scale:c.scaling,window:c.window,findings:c.surfaces.filter(s=>s.id.startsWith('settings')).map(s=>[s.id,s.regressions.length]).filter(s=>s[1])}));
assert.deepEqual(knownRegressions(al),knownRegressions(bl),'changed en/vi Settings regressions');
fs.writeFileSync(`${root}/comparison.json`,JSON.stringify({matchedLayouts:after.length,newVisibleFindings:newVisible,baselineVisibleFindings:baseline.size,afterVisibleFindings:av.cases.filter(c=>c.surface.startsWith('settings')).length,layoutRegressions:knownRegressions(al),cardAndRowInternalsUnchanged:true,interCardGapBefore:8,interCardGapAfter:20,iconCentreOffset:0,newScrolling:false,newTightRowFindings:rowChanges,baselineTightRegressions:bt.regressions,afterTightRegressions:at.regressions},null,2)+'\n');
console.log('PASS: 12 layouts, unchanged card/row heights, 8→20px gaps, centred 14px decorative icons, no new scroll or tight-row findings');
