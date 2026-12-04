// Mechanical source proof: compare the original C5 English values against be8211a,
// independently of en-baseline.json. HTML entities and dynamic argument names are
// normalized; fixed wording, punctuation and placeholder count must match exactly.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
const require = createRequire(new URL('../../package.json', import.meta.url));
const { parse } = require('svelte/compiler');
const ts = require('typescript');
const root = path.resolve(import.meta.dirname, '../../..');
const git = (...args) => execFileSync('git', ['-C', root, ...args], { encoding: 'utf8' });
const base = 'be8211a';
const inventory = JSON.parse(fs.readFileSync(path.join(root, 'docs/i18n/c5-new-keys.json'), 'utf8'));
const catalog = JSON.parse(fs.readFileSync(path.join(root, 'locale/catalog.json'), 'utf8'));
const files = git('ls-tree', '-r', '--name-only', base, 'frontend/src/components', 'frontend/src/lib', 'bridge/format.go', 'model/action.go').trim().split('\n')
 .filter(f => !f.includes('.test.') && /\.(svelte|ts|go)$/.test(f));
const candidates = [];
const canonical = s => s.replace(/\$?\{[^{}]*\}/g, '{}').replace(/%d/g, '{}');
for (const file of files) {
 const source = git('show', `${base}:${file}`);
 const add = (text, offset, kind, original = text) => candidates.push({ file, line: source.slice(0, offset).split('\n').length, kind, original, rendered: text, canonical: canonical(text) });
 if (file.endsWith('.svelte')) {
  const ast = parse(source, { modern: true });
  const walk = n => {
   if (Array.isArray(n)) {
    // Preserve adjacent markup text and interpolation in their original order.
    let run = [], start = 0;
    const flush = () => { if (run.length) add(run.join('').trim(), start, 'markup with interpolation', source.slice(start, end)); run = []; };
    let end = 0;
    for (const child of n) {
     if (child?.type === 'Text' || child?.type === 'ExpressionTag') {
      if (!run.length) start = child.start;
      run.push(child.type === 'Text' ? child.data : '{}'); end = child.end;
     } else flush();
     walk(child);
    }
    flush(); return;
   }
   if (!n || typeof n !== 'object') return;
   if (n.type === 'Text') add(n.data.trim(), n.start, 'markup literal', source.slice(n.start,n.end));
   if (n.type === 'Literal' && typeof n.value === 'string') add(n.value, n.start, 'JavaScript literal', source.slice(n.start,n.end));
   if (n.type === 'TemplateLiteral') add(n.quasis.map(q=>q.value.cooked).join('{}'), n.start, 'JavaScript template', source.slice(n.start,n.end));
   for (const [key,value] of Object.entries(n)) if (!['start','end','loc','metadata'].includes(key)) walk(value);
  };
  walk(ast.fragment); walk(ast.instance?.content);
 } else if (file.endsWith('.ts')) {
  const ast = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const visit = n => {
   if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) add(n.text, n.getStart(ast), 'TypeScript literal', n.getText(ast));
   if (ts.isTemplateExpression(n)) add([n.head.text,...n.templateSpans.map(s=>s.literal.text)].join('{}'), n.getStart(ast), 'TypeScript template', n.getText(ast));
   ts.forEachChild(n,visit);
  }; visit(ast);
 } else {
  for (const match of source.matchAll(/"(?:[^"\\]|\\.)*"/g)) {
   try { add(JSON.parse(match[0]), match.index, 'Go literal / fmt template', match[0]); } catch {}
  }
 }
 // Original concatenated labels: retain the literal prefix and replace only
 // the dynamic suffix with a placeholder. The source expression is recorded.
 const compositions = [
  [/return "Key Press: " \+ strings\.Join\(parts, " → "\)/g, 'Key Press: {}'],
  [/return "Key Down: " \+ strings\.ToLower\(a\.Key\)/g, 'Key Down: {}'],
  [/return "Key Up: " \+ strings\.ToLower\(a\.Key\)/g, 'Key Up: {}'],
 ];
 for (const [pattern,text] of compositions) for (const match of source.matchAll(pattern)) add(text,match.index,'Go concatenation',match[0]);
}
const rows = Object.entries(inventory).map(([id, entry]) => {
 const en = catalog[id].en;
 const match = candidates.find(c => c.canonical === canonical(en));
 return { id, en, pass: en === entry.en && !!match, source: match ?? null };
});
const old = JSON.parse(git('show', `${base}:locale/catalog.json`));
const oldEnglishUnchanged = Object.entries(old).every(([id, entry])=>JSON.stringify(catalog[id].en)===JSON.stringify(entry.en));
const typeTitleRows = Object.entries(catalog).filter(([id])=>/^editor\.type[A-Z]/.test(id)).map(([id,entry])=>({id,en:entry.en,pass:candidates.some(c=>c.canonical===entry.en),source:candidates.find(c=>c.canonical===entry.en)??null}));
const out = path.join(root, 'frontend/sim/e2e/evidence/i18n/editor/checks/english-literal-proof.json');
fs.writeFileSync(out, JSON.stringify({ base:git('rev-parse',base).trim(), originalNewKeys: rows.length, matched: rows.filter(r=>r.pass).length, oldEnglishUnchanged, rows, typeTitleRows }, null, 2)+'\n');
for (const row of rows.filter(r=>!r.pass)) console.error('NO SOURCE MATCH',row.id,JSON.stringify(row.en));
console.log(`${rows.every(r=>r.pass)&&oldEnglishUnchanged?'PASS':'FAIL'}: ${rows.filter(r=>r.pass).length}/${rows.length} original C5 English keys match pre-migration source; existing catalogue English unchanged=${oldEnglishUnchanged}`);
if (!rows.every(r=>r.pass) || !typeTitleRows.every(r=>r.pass) || !oldEnglishUnchanged) process.exitCode=1;
