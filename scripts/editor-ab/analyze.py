"""Temporary same-VM experiment; milliseconds, nearest-rank p90, paired rounds."""
import json, math, pathlib, random, re, statistics, sys
# Keep console output readable even when redirected through a Windows code page.
if hasattr(sys.stdout, 'reconfigure'):
    sys.stdout.reconfigure(errors='backslashreplace')
root = pathlib.Path(sys.argv[1])
rx = re.compile(r'^open-latency (\w+) #(\d+) visible=(\d+)ms usable=(\d+)ms firstFrame=\[(.*?)\] blankFrames=(\d+) \|(.*)$')
trials, failures = [], []
for variant in ['A', 'B']:
    for round_no in range(1, 4):
        directory = root / f'{variant}-r{round_no}'
        for line in (directory / 'stdout.txt').read_text(encoding='utf-8-sig').splitlines():
            m = rx.match(line)
            if not m:
                continue
            kind, index, visible, usable, frame, blank, raw = m.groups()
            marks = {}
            for key, value in re.findall(r'([\w:-]+)=(-?\d+)', raw):
                marks.setdefault(key, []).append(int(value))
            trials.append(dict(binary=variant, round=round_no, kind=kind, trial=int(index), visible=int(visible), usable=int(usable), frame=frame, blank=int(blank), marks=marks, raw=line))
        result = json.loads((directory / 'supcua-v2.exe.selftest-production.json').read_text(encoding='utf-8-sig'))
        failed = [s for s in result['steps'] if not s.get('ok')]
        failures.extend(dict(binary=variant, round=round_no, **s) for s in failed)
        latency = [s for s in result['steps'] if s['name'].startswith('open latency:')]
        assert {s['name'] for s in latency} >= {'open latency: new', 'open latency: dblclick', 'open latency: edit'} and all(s['ok'] for s in latency), (variant, round_no, latency)
        for kind in ['new', 'dblclick', 'edit']:
            rows = [r for r in trials if r['binary'] == variant and r['round'] == round_no and r['kind'] == kind]
            assert sorted(r['trial'] for r in rows) == list(range(6)), (variant, round_no, kind)
            assert all(r['blank'] == 0 for r in rows)

def med(values):
    return statistics.median(values)

def p90(values):
    return sorted(values)[math.ceil(len(values) * .9) - 1]

repeats = [r for r in trials if r['trial'] > 0]
lines = ['# Same-VM editor A/B', '', 'Plain production binaries; chronological A1 B1 A2 B2 A3 B3. Trial 0 is reported separately; trials 1–5 form repeat statistics. p90 is nearest rank. All values are milliseconds.', '', '| Binary | Entry | Repeat n | Visible median / p90 | Usable median / p90 | First opens visible / usable (rounds 1–3) |', '|---|---|---|---|---|---|']
aggregates = []
for variant in ['A', 'B']:
    for kind in ['new', 'dblclick', 'edit', 'pooled']:
        rows = [r for r in repeats if r['binary'] == variant and (kind == 'pooled' or r['kind'] == kind)]
        first = [r for r in trials if r['binary'] == variant and r['trial'] == 0 and (kind == 'pooled' or r['kind'] == kind)]
        item = dict(binary=variant, kind=kind, n=len(rows), visible_median=med([r['visible'] for r in rows]), visible_p90=p90([r['visible'] for r in rows]), usable_median=med([r['usable'] for r in rows]), usable_p90=p90([r['usable'] for r in rows]))
        aggregates.append(item)
        lines.append(f"| {variant} | {kind} | {len(rows)} | {item['visible_median']:g} / {item['visible_p90']} | {item['usable_median']:g} / {item['usable_p90']} | " + ', '.join(f"{r['visible']}/{r['usable']}" for r in first) + ' |')
lines += ['', '| Entry | Metric | Paired round differences B−A | Mean | Min / max | Paired-round bootstrap 95% interval |', '|---|---|---|---|---|---|']
paired = []
rng = random.Random(20261130)
for kind in ['new', 'dblclick', 'edit', 'pooled']:
    for metric in ['visible', 'usable']:
        differences = []
        for round_no in range(1, 4):
            vals = {v: [r[metric] for r in repeats if r['binary'] == v and r['round'] == round_no and (kind == 'pooled' or r['kind'] == kind)] for v in ['A', 'B']}
            differences.append(med(vals['B']) - med(vals['A']))
        samples = sorted(statistics.mean(rng.choices(differences, k=3)) for _ in range(10000))
        item = dict(kind=kind, metric=metric, round_differences=differences, mean=statistics.mean(differences), minimum=min(differences), maximum=max(differences), bootstrap95=[samples[249], samples[9749]])
        paired.append(item)
        lines.append(f"| {kind} | {metric} | {differences} | {item['mean']:.2f} | {min(differences):g} / {max(differences):g} | {samples[249]:.2f} / {samples[9749]:.2f} |")
summary = ['## Pooled comparison', '', 'Sign convention: B−A; positive means B is slower. Pooled medians use all repeat trials. The paired estimator is the mean of per-round paired median differences; its bootstrap interval is not an interval for the difference of pooled medians.', '']
for metric in ['visible', 'usable']:
    pooled = {v: next(a[f'{metric}_median'] for a in aggregates if a['binary'] == v and a['kind'] == 'pooled') for v in ['A', 'B']}
    delta = pooled['B'] - pooled['A']
    estimate = next(p for p in paired if p['kind'] == 'pooled' and p['metric'] == metric)
    low, high = estimate['bootstrap95']
    summary.append(f"- {metric.capitalize()}: pooled median A {pooled['A']:g} ms / B {pooled['B']:g} ms; B−A {delta:+g} ms. Mean of paired round median differences B−A {estimate['mean']:+.2f} ms; bootstrap 95% interval [{low:g}, {high:g}] ms.")
    verdict = 'within 10 ms' if delta <= 10 else f'B slower by {delta:g} ms'
    uncertainty = 'exceeds 10 ms' if high > 10 else 'does not exceed 10 ms'
    summary.append(f'- {metric.capitalize()} verdict: {verdict}; bootstrap upper bound {high:g} ms {uncertainty}.')
lines[2:2] = summary + ['']
lines += ['', 'Bootstrap resamples the three paired rounds (10,000 samples, fixed seed); three clusters give limited precision.', '', '| Binary | Controller | Nav | Mount | DCL | Ready | Session | Measured last | Placed | Painted | Shown | Mount→session | Measure retry |', '|---|---|---|---|---|---|---|---|---|---|---|---|---|']
stages = {}
keys = ['controller-ready', 'page:nav', 'page:mounted', 'page:dcl', 'rpc-windowReady', 'page:session', 'rpc-measured', 'placed', 'page:painted', 'shown']
for variant in ['A', 'B']:
    rows = [r for r in repeats if r['binary'] == variant]
    values = {key: med([r['marks'][key][-1] for r in rows]) for key in keys}
    values['mount_to_session'] = med([r['marks']['page:session'][0] - r['marks']['page:mounted'][0] for r in rows])
    values['measure_retry'] = med([r['marks']['rpc-measured'][-1] - r['marks']['rpc-measured'][0] for r in rows])
    stages[variant] = values
    lines.append('| ' + variant + ' | ' + ' | '.join(f'{v:g}' for v in values.values()) + ' |')
lines += ['', f'Full-suite failed steps (including unrelated post-latency checks): {len(failures)}. See analysis.json. No latency failure or blank frame is permitted.']
(root / 'analysis.json').write_text(json.dumps(dict(trials=trials, aggregates=aggregates, paired=paired, stages=stages, failures=failures), indent=2), encoding='utf-8')
report = '\n'.join(lines) + '\n'
(root / 'REVIEW.md').write_text(report, encoding='utf-8')
print(report)
