// User-visible verification of raw scan findings. Scroll only containers a user can scroll;
// scrollIntoView also scrolls overflow:hidden boxes and therefore cannot establish visibility.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

export async function auditVisible(page, findings, context, outDir) {
  const candidates=await page.evaluate(findings=>{
    const all=[...document.querySelectorAll('*')], byIndex=new Map();
    for(const f of findings){const m=f.selector.match(/element-index=(\d+)/);if(m)byIndex.set(+m[1],true);}
    for(const [i,e]of all.entries())if(getComputedStyle(e).textOverflow==='ellipsis'&&e.textContent.trim())byIndex.set(i,true);
    return [...byIndex.keys()];
  },findings);
  const cases=[],artifacts=[],covered=[];
  for(const index of candidates){
    const result=await page.evaluate(async ({index,findings})=>{
      const all=[...document.querySelectorAll('*')],el=all[index];if(!el)return null;
      const original=findings.filter(f=>f.selector.includes(`element-index=${index}]`));
      const rect=r=>({left:r.left,top:r.top,right:r.right,bottom:r.bottom,width:r.width,height:r.height});
      const hidden=el.closest('[inert],[hidden]')||getComputedStyle(el).display==='none'||!el.getClientRects().length;
      if(hidden)return {artifact:true,reason:'hidden or intentionally inert subtree',index,original};
      // Restore hidden ancestors: automatic control reachability can scroll these even though users cannot.
      for(let p=el.parentElement;p;p=p.parentElement){const cs=getComputedStyle(p);if(['hidden','clip'].includes(cs.overflowX))p.scrollLeft=0;if(['hidden','clip'].includes(cs.overflowY))p.scrollTop=0;}
      for(let p=el.parentElement;p;p=p.parentElement){const cs=getComputedStyle(p),r=el.getBoundingClientRect(),pr=p.getBoundingClientRect();
        if(/auto|scroll/.test(cs.overflowY)&&p.scrollHeight>p.clientHeight)p.scrollTop+=r.top-(pr.top+p.clientHeight/2-r.height/2);
        if(/auto|scroll/.test(cs.overflowX)&&p.scrollWidth>p.clientWidth)p.scrollLeft+=Math.min(0,r.left-pr.left)+Math.max(0,r.right-pr.right);
      }
      await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
      const r=el.getBoundingClientRect(),cs=getComputedStyle(el),range=document.createRange();range.selectNodeContents(el);const tr=range.getBoundingClientRect();
      let clip={left:0,top:0,right:innerWidth,bottom:innerHeight};
      for(let p=el;p;p=p.parentElement){const ps=getComputedStyle(p),pr=p.getBoundingClientRect();
        if(/hidden|clip|auto|scroll/.test(ps.overflowX)){clip.left=Math.max(clip.left,pr.left);clip.right=Math.min(clip.right,pr.right);}
        if(/hidden|clip|auto|scroll/.test(ps.overflowY)){clip.top=Math.max(clip.top,pr.top);clip.bottom=Math.min(clip.bottom,pr.bottom);}
      }
      const visible=r.right>clip.left&&r.left<clip.right&&r.bottom>clip.top&&r.top<clip.bottom&&r.width>0&&r.height>0;
      const cut={x:Math.max(0,clip.left-tr.left,tr.right-clip.right),y:Math.max(0,clip.top-tr.top,tr.bottom-clip.bottom)};
      if(/hidden|clip/.test(cs.overflowX))cut.x=Math.max(cut.x,el.scrollWidth-el.clientWidth);
      if(/hidden|clip/.test(cs.overflowY))cut.y=Math.max(cut.y,el.scrollHeight-el.clientHeight);
      const point={x:r.left+r.width/2,y:r.top+r.height/2},top=document.elementFromPoint(point.x,point.y);
      const covered=point.x>=0&&point.x<innerWidth&&point.y>=0&&point.y<innerHeight&&top&&!el.contains(top)&&!top.contains(el);
      const describe=e=>e?`${e.tagName.toLowerCase()}${e.id?'#'+e.id:''}${typeof e.className==='string'?'.'+e.className.trim().split(/\s+/).join('.'):''}`:null;
      const text=el.textContent.trim()||el.getAttribute('aria-label')||el.getAttribute('title')||'';
      const control=el.matches('button,a,input,select,textarea,[role=switch],[role=button],[tabindex]');
      const originalCovered=original.filter(f=>f.kind==='covered');
      const coverDiagnosis=originalCovered.length?{index,text,ariaLabel:el.getAttribute('aria-label'),selector:describe(el),interpretation:top?.closest('.picker-pop')?'expected open ProcessPicker popup occlusion; dismissing restores target':el.matches('button.link')&&covered?'real hit-target overlap; label can remain visible through transparent hotkey span':covered?'persistent overlap':'scanner scroll/paint artifact',rawCoverers:originalCovered.map(f=>f.coveredBy),recheckedCoverer:describe(top),classification:covered&&control&&visible?'real overlap':'scanner artifact: synchronous scroll position / offscreen centre; clear after user-scroll and paint'}:null;
      const base={index,selector:describe(el),text,tooltip:el.closest('[title]')?.getAttribute('title')??null,rect:rect(r),textRect:rect(tr),clip,cut,scrollWidth:el.scrollWidth,clientWidth:el.clientWidth,coverer:covered?describe(top):null,original,coverDiagnosis};
      if(!visible&&control&&original.some(f=>f.kind==='unreachable'))return {...base,artifact:false,kind:'unreachable control'};
      if(!visible)return {...base,artifact:true,reason:'offscreen content cannot be brought into the visible clip by user-scrollable containers'};
      if(control&&covered)return {...base,kind:'covered',artifact:false};
      // Text may itself sit under a different control. Count glyph clipping only where there is direct text.
      const directText=[...el.childNodes].some(n=>n.nodeType===3&&n.textContent.trim());
      if(directText&&(cut.x>1||cut.y>1)&&tr.width>0&&tr.height>0)return {...base,kind:'clipped/truncated',artifact:false};
      return {...base,artifact:true,reason:original.length?'raw finding clears after user-scroll and paint, or represents a non-text wrapper':'ellipsis box fits its full text'};
    },{index,findings});
    if(!result)continue;
    if(result.coverDiagnosis)covered.push({...context,...result.coverDiagnosis});
    if(result.artifact){artifacts.push({...context,...result});continue;}
    const name=crypto.createHash('sha256').update(JSON.stringify([context.family,context.lang,context.scaling,context.viewport,result.selector,result.text,result.kind,Math.round(result.cut.x),Math.round(result.cut.y),result.coverer])).digest('hex').slice(0,16)+'.png';
    const shot=path.join('visible-shots',name);fs.mkdirSync(path.join(outDir,'visible-shots'),{recursive:true});
    if(!fs.existsSync(path.join(outDir,shot)))await page.screenshot({path:path.join(outDir,shot)});
    cases.push({...context,...result,screenshot:shot});
  }
  return {cases,artifacts,covered};
}
