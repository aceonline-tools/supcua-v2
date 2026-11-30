import { describe, expect, it, beforeEach } from 'vitest';
import { flushSync } from 'svelte';
import { catalog, parseLocale } from './catalog';
import { errorId, errorMessage, toErrorRef } from './errors';
import { i18n, render, t } from './i18n.svelte';
import { ApiError } from '../api/client';
import { generate } from '../../../scripts/i18n-gen.mjs';
import idsGen from './ids.gen.ts?raw';
import migratedFiles from './migrated.json';
import allowlist from '../../i18n-allow.json';
import enrollmentExclusions from './enrollment-exclusions.json';
import { applyAllowlist, scanSource, validateCatalog, type AllowEntry } from './lint';

const raw = import.meta.glob(['../**/*.ts', '../**/*.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const sources: Record<string, string> = Object.fromEntries(Object.entries(raw).map(([p, v]) => [p.startsWith('./') ? `i18n/${p.slice(2)}` : p.replace(/^\.\.\//, ''), v]));
const source = (rel: string): string => sources[rel.replace(/^src\//, '')];

describe('catalogue parity (contract 7.1)', () => {
  it('has no problems', () => {
    const { problems } = validateCatalog(catalog);
    expect(problems).toEqual([]);
  });

  it('fails when a translation is missing or wrong (negative proofs)', () => {
    const mut = (f: (c: typeof catalog) => void) => {
      const c = structuredClone(catalog);
      f(c);
      return validateCatalog(c).problems;
    };
    expect(mut((c) => { c['tray.exit'].vi = ''; }).length).toBeGreaterThan(0);
    expect(mut((c) => { delete (c['tray.exit'] as Partial<typeof c[string]>).vi; }).length).toBeGreaterThan(0);
    expect(mut((c) => { c['tray.exit'].vi = c['tray.exit'].en; }).length).toBeGreaterThan(0);
    expect(mut((c) => { c['tray.tooltipRunning'].vi = 'supcua-v2'; }).length).toBeGreaterThan(0);
    expect(mut((c) => { c['x.n'] = { en: { one: '{n} a', other: '{n} as' }, vi: { one: '{n} b' } }; }).length).toBeGreaterThan(0);
  });

  it('requires Vietnamese for every catalog id (negative proofs)', () => {
    for (const id of Object.keys(catalog)) {
      const c = structuredClone(catalog);
      delete (c[id] as Partial<typeof c[string]>).vi;
      expect(validateCatalog(c).problems, id).toContain(`${id}: missing vi`);
    }
    const c = structuredClone(catalog);
    c['tray.exit'].vi = c['tray.exit'].en;
    c['tray.exit'].same = true;
    delete c['tray.exit'].why;
    expect(validateCatalog(c).problems).toContain('tray.exit: same needs why');
  });

  it('keeps ids.gen.ts fresh', () => {
    expect(idsGen).toBe(generate(catalog));
  });

  const missingRefs = (files: Record<string, string>, c = catalog) => {
    const missing: string[] = [];
    for (const [f, src] of Object.entries(files)) {
      if (/\.test\.ts$|lint\.ts$/.test(f)) continue;
      const re = f.endsWith('ids.gen.ts') ? /['"`]([A-Za-z][\w.]*)['"`]\s*:/g : /(?:^|[^\w.$])t\(\s*['"`]([A-Za-z][\w.]*)['"`]/g;
      for (const m of src.matchAll(re)) if (!(m[1] in c)) missing.push(`${f}: ${m[1]}`);
    }
    return missing;
  };
  it('references only existing ids, including generated ids', () => {
    expect(missingRefs(sources)).toEqual([]);
  });
  it('rejects unknown frontend and generated references (negative proofs)', () => {
    expect(missingRefs({ 'a.svelte': "{t('t5a.absent')}" })).toEqual(['a.svelte: t5a.absent']);
    expect(missingRefs({ 'ids.gen.ts': "'t5a.absent': {};" })).toEqual(['ids.gen.ts: t5a.absent']);
    const c = structuredClone(catalog); delete c['tray.exit'];
    expect(missingRefs({ 'a.ts': "t('tray.exit')" }, c)).toHaveLength(1);
  });

});

describe('runtime', () => {
  beforeEach(() => i18n.set('en'));

  it('renders both languages, params, plurals and falls back to the id', () => {
    expect(render('en', 'tray.exit')).toBe('Exit');
    expect(render('vi', 'tray.exit')).toBe('Thoát');
    expect(render('vi', 'tray.tooltipRunning', { script: 'Farm' })).toBe('supcua-v2 - Đang bật - Đang chạy: Farm');
    expect(render('en', 'no.such.id')).toBe('no.such.id');
    const c = catalog as Record<string, unknown>;
    c['x.count'] = { en: { one: '{n} script', other: '{n} scripts' }, vi: { other: '{n} kịch bản' } };
    expect(render('en', 'x.count', { n: 1 })).toBe('1 script');
    expect(render('en', 'x.count', { n: 3 })).toBe('3 scripts');
    expect(render('vi', 'x.count', { n: 3 })).toBe('3 kịch bản');
    delete c['x.count'];
  });

  it('falls back to English, then the id, instead of throwing (missing translations)', () => {
    const c = catalog as Record<string, unknown>;
    c['x.noVi'] = { en: 'English' };
    c['x.neither'] = {};
    c['x.viPluralNoOther'] = { en: { one: '{n} a', other: '{n} as' }, vi: { one: '{n} b' } };
    c['x.viNull'] = { en: 'English', vi: null };
    expect(render('vi', 'x.noVi')).toBe('English');
    expect(render('en', 'x.noVi')).toBe('English');
    expect(render('vi', 'x.neither')).toBe('x.neither');
    expect(render('en', 'x.neither')).toBe('x.neither');
    expect(render('vi', 'x.viPluralNoOther', { n: 2 })).toBe('2 as');
    expect(render('vi', 'x.viNull')).toBe('English');
    for (const k of ['x.noVi', 'x.neither', 'x.viPluralNoOther', 'x.viNull']) delete c[k];
  });

  it('t() is reactive to the language', () => {
    expect(t('settings.language')).toBe('Language');
    i18n.set('vi');
    flushSync();
    expect(t('settings.language')).toBe('Ngôn ngữ');
    expect(document.documentElement.lang).toBe('vi');
  });

  it('parses locales like the Go side', () => {
    expect(parseLocale(' VI-vn ')).toBe('vi');
    expect(parseLocale('fr')).toBeNull();
    expect(parseLocale(5)).toBeNull();
  });
});

describe('retained errors re-render on a language switch', () => {
  it('translates at presentation time, with fallbacks', () => {
    i18n.set('en');
    const ref = toErrorRef(new ApiError({ code: 'NAME_TAKEN', message: 'server english' }));
    expect(errorMessage(ref)).toBe('a script with this name already exists');
    i18n.set('vi');
    expect(errorMessage(ref)).toBe('Đã có kịch bản trùng tên');
    expect(errorMessage(toErrorRef(new Error('boom')))).toBe('Đã xảy ra lỗi');
    const unknown = { code: 'FUTURE_CODE' as never, fallback: 'server text' };
    expect(errorId(unknown)).toBe('');
    expect(errorMessage(unknown)).toBe('server text');
    expect(errorMessage({ code: 'FUTURE_CODE' as never })).toBe('Lỗi nội bộ');
    i18n.set('en');
  });
});

describe('literal scan (contract 7.2)', () => {
  const scan = (f: string, s: string) => scanSource(f, s).map((h) => h.text);

  it('flags text nodes, accessible attributes, expression literals and named fields', () => {
    expect(scan('a.svelte', '<p>Hello world</p>')).toContain('Hello world');
    expect(scan('a.svelte', '<button aria-label="Close">x</button>')).toContain('Close');
    expect(scan('a.svelte', '<input title="Pick one" placeholder="auto" />')).toEqual(['Pick one', 'auto']);
    expect(scan('a.svelte', "<p>{ok ? 'Saved changes' : t('x.y')}</p>")).toEqual(['Saved changes']);
    expect(scan('a.svelte', "<button aria-label={on ? 'Stop' : 'Go'}></button>")).toEqual(['Stop', 'Go']);
    expect(scan('a.svelte', '<script lang="ts">\n  let error = $state("");\n  error = \'Something bad happened\';\n  const label = \'Dark\';\n</script>')).toEqual(['Something bad happened', 'Dark']);
    expect(scan('s.ts', "export const errText = { a: 'Update failed' };\nfunction statusText() { return 'Idle'; }")).toEqual(['Update failed', 'Idle']);
  });

  it('cannot be bypassed with plain literals in text expressions or String() wrappers (negative proofs)', () => {
    expect(scan('a.svelte', '<p>{"hello"}</p>')).toEqual(['hello']);
    expect(scan('a.svelte', "<p>{ok ? 'yes' : 'no'}</p>")).toEqual(['yes', 'no']);
    expect(scan('a.svelte', '<script lang="ts">\n  let label = String("Hello world");\n</script>\n<p>{label}</p>')).toEqual(['Hello world']);
    expect(scan('a.svelte', '<script lang="ts">\n  let label = String("hello");\n</script>')).toEqual(['hello']);
    expect(scan('a.svelte', '<p>{String("hello")}</p>')).toEqual(['hello']);
    expect(scan('a.svelte', '<p class={on ? "active" : ""} data-x={"abc"}>{t(\'a.b\')}</p>')).toEqual([]);
  });

  it('ignores comparison operands and conditional tests but still scans the displayed branches', () => {
    expect(scan('a.svelte', '<p>{status === "idle" ? t(\'a.b\') : t(\'a.c\')}</p>')).toEqual([]);
    expect(scan('a.svelte', '<input onkeydown={(e) => { if (e.key === "Enter") go(); }} />')).toEqual([]);
    expect(scan('a.svelte', '<p>{kind !== "idle" && "Not idle"}</p>')).toEqual(['Not idle']);
    expect(scan('a.svelte', '<p>{status === "idle" ? "Waiting here" : "Busy right now"}</p>')).toEqual(['Waiting here', 'Busy right now']);
    expect(scan('a.svelte', '<p>{(a === "x" ? "Visible one" : "b") + (b == "Hello" ? t(\'a.b\') : t(\'a.c\'))}</p>')).toEqual(['Visible one', 'b']);
  });

  it('ignores ids, css, calls to t(), types, comparisons, logs and imports', () => {
    expect(scan('a.svelte', '<script lang="ts">\n  import x from "./y";\n  type K = "Hello World";\n  const cls = "active";\n  console.warn("Something went wrong here");\n  if (k === "Escape") {}\n</script>\n<p class="x y">{t(\'a.b\')}</p>')).toEqual([]);
  });

  const unenrolled = (files: Record<string,string>, enrolled = new Set<string>(migratedFiles)) => {
    const exclusions=new Set(enrollmentExclusions.map(x=>x.file));
    return Object.entries(files).filter(([f])=>!/\.test\.ts$/.test(f)).flatMap(([f,src])=>{
      const file=`src/${f}`;
      if(enrolled.has(file)||exclusions.has(file))return [];
      const hits=scanSource(file,src);
      return hits.length?hits:[{file,line:1,text:'Source requires enrollment or an explicit exclusion reason'}];
    });
  };
  it('enrolls or explicitly justifies every frontend source, including api', () => {
    expect(unenrolled(sources)).toEqual([]);
    for(const x of enrollmentExclusions){expect(source(x.file),x.file).toBeTypeOf('string');expect(x.reason.trim().length).toBeGreaterThan(20);}
  });
  it('rejects unenrolled component and API prose (enrollment negative proof)', () => {
    expect(unenrolled({'components/New.svelte':'<p>Untranslated prose</p>'})).toEqual([expect.objectContaining({text:'Untranslated prose'})]);
    expect(unenrolled({'api/new.ts':"export const message = 'Untranslated prose';"})).toEqual([expect.objectContaining({text:'Untranslated prose'})]);
    const files={'components/Toggle.svelte':source('src/components/Toggle.svelte')};
    const enrolled=new Set<string>(migratedFiles);enrolled.delete('src/components/Toggle.svelte');
    expect(unenrolled(files,enrolled)).not.toEqual([]);
  });

  it('keeps the migrated files clean against the reviewed allowlist, and the allowlist honest', () => {
    const migrated: string[] = migratedFiles;
    const allow = allowlist as AllowEntry[];
    for (const f of migrated) expect(source(f), `${f} must exist`).toBeTypeOf('string');
    const hits = migrated.flatMap((f) => scanSource(f, source(f)));
    const r = applyAllowlist(hits, allow, migrated);
    expect(r.unlisted).toEqual([]);
    expect(r.stale).toEqual([]);
    expect(r.badReason).toEqual([]);
  });

  it('fails on an unlisted literal, a stale entry and a bad reason (negative proofs)', () => {
    const hits = scanSource('src/components/X.svelte', '<p>Brand new text</p>');
    expect(applyAllowlist(hits, [], ['src/components/X.svelte']).unlisted).toHaveLength(1);
    const stale: AllowEntry = { file: 'src/components/X.svelte', match: 'gone', reason: 'brand' };
    expect(applyAllowlist(hits, [stale], ['src/components/X.svelte']).stale).toEqual([stale]);
    const bad: AllowEntry = { file: 'src/components/X.svelte', match: 'Brand new text', reason: 'because' };
    expect(applyAllowlist(hits, [bad], ['src/components/X.svelte']).badReason).toEqual([bad]);
  });
});
