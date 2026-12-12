"""Read-only. Compare the reanchor tool's edit of test/perf/budgets.json with the prediction.
Run: python3 -I -B check_diff.py REPO BASE_REV predicted.json MODE
MODE r1 = every predicted row except the W row; r1r2 = every predicted row.
Exit 0 only if the written file equals the base with exactly the predicted values applied,
apart from the basis of each changed bench row and each changed platform's set_from (the
tool composes those: they must name the run and, for set_from, extend the old text).
Runs git show and git diff only (read-only). No Go."""
import copy, json, subprocess, sys

repo, base, predp, mode = sys.argv[1:5]
pred = json.load(open(predp))
W = pred['w_row']
run = str(pred['run'])


def git(*a):
    return subprocess.run(['git', '--no-optional-locks', '-C', repo] + list(a), capture_output=True, text=True, check=True).stdout


old_text = git('show', base + ':test/perf/budgets.json')
new_text = open(repo + '/test/perf/budgets.json').read()
old, new = json.loads(old_text), json.loads(new_text)
exp = copy.deepcopy(old)
problems = []


def rows_of(doc, plat):
    return doc['benchmarks'] if plat == 'darwin/arm64' else doc['platforms'][plat]['benchmarks']


n_bench = 0
for plat, rows in pred['bench'].items():
    nr = {r['name']: r for r in rows_of(new, plat)}
    for r in rows_of(exp, plat):
        if r['name'] in rows and (mode == 'r1r2' or r['name'] != W):
            b, a = rows[r['name']]
            r['measured_bytes_per_op'] = r['bytes_per_op_max'] = b
            r['measured_allocs_per_op'] = r['allocs_per_op_max'] = a
            basis = nr[r['name']].get('basis', '')
            if run not in basis or 'bench-' not in basis:
                problems.append('basis of %s %s does not name run %s and its artifact' % (plat, r['name'], run))
            r['basis'] = basis
            n_bench += 1
n_rss = 0
for plat, kinds in pred['rss'].items():
    po, pn = exp['platforms'][plat], new['platforms'][plat]
    changed = False
    for kind, ids in kinds.items():
        for i, v in ids.items():
            if kind == 'case_budgets':
                if po[kind][i] != v:
                    changed = True
                po[kind][i] = v
            else:
                if po[kind][i]['p50'] != v:
                    changed = True
                po[kind][i]['p50'] = po[kind][i]['p95'] = v
            n_rss += 1
    if changed:
        sf_old, sf_new = old['platforms'][plat]['set_from'], pn['set_from']
        if not (sf_new.startswith(sf_old) and run in sf_new[len(sf_old):]):
            problems.append('set_from of %s does not extend the old text with a sentence naming run %s' % (plat, run))
        po['set_from'] = sf_new
sync = {k: v[1] for k, v in pred['entries_sync'].items()}
for e in exp['entries']:
    if e['id'] in sync:
        # an entry follows its benchmark's row only when that row was edited
        e['alloc_bytes_max'] = sync[e['id']]


def isnum(x):
    return isinstance(x, (int, float)) and not isinstance(x, bool)


def walk(a, b, p, out):
    if isnum(a) and isnum(b):
        if a != b:
            out.append('%s: expected %r written %r' % (p, a, b))
    elif type(a) != type(b):
        out.append('%s: type %s vs %s' % (p, type(a).__name__, type(b).__name__))
    elif isinstance(a, dict):
        for k in sorted(set(a) | set(b)):
            if k not in a or k not in b:
                out.append('%s.%s: key only in %s' % (p, k, 'written' if k in b else 'expected'))
            else:
                walk(a[k], b[k], p + '.' + k, out)
    elif isinstance(a, list):
        if len(a) != len(b):
            out.append('%s: length %d vs %d' % (p, len(a), len(b)))
        else:
            for i, (x, y) in enumerate(zip(a, b)):
                walk(x, y, '%s[%d]' % (p, i), out)
    elif a != b:
        out.append('%s: expected %r written %r' % (p, a, b))


diffs = []
walk(exp, new, '$', diffs)
problems += diffs[:25]
ol, nl = old_text.split('\n'), new_text.split('\n')
if len(ol) != len(nl):
    problems.append('line count %d -> %d' % (len(ol), len(nl)))
chg = [i + 1 for i, (x, y) in enumerate(zip(ol, nl)) if x != y]
want = pred['changed_lines']['budgets.json']
if mode == 'r1r2':
    want = None
if want is not None and len(chg) != len(want):
    problems.append('budgets.json lines changed %d, predicted %d' % (len(chg), len(want)))
note = '' if want is None or chg == want else ' (line numbers differ from the proxy prediction: %s vs %s; counts decide)' % (chg, want)
gen = git('diff', '--numstat', base, '--', 'internal/budget/budgets_gen.go').split()
if gen[:2] != ['1', '1']:
    problems.append('budgets_gen.go numstat %s, predicted 1 1' % gen[:2])
rev = git('diff', '-U0', base, '--', 'test/tools/hygiene/reviewed.txt').split('\n')
chrev = [l for l in rev if l[:1] in ('+', '-') and not l.startswith(('+++', '---'))]
foreign = [l[:90] for l in chrev if not l[1:].startswith('test/perf/budgets.json ')]
if foreign:
    problems.append('reviewed.txt changes outside budgets.json rows: %s' % foreign[:3])
print('mode %s: bench rows edited %d, RSS ids %d, budgets.json lines changed %d%s' % (mode, n_bench, n_rss, len(chg), note))
print('budgets_gen.go numstat %s ; reviewed.txt lines added/removed %d/%d' % (gen[:2], sum(1 for l in chrev if l[0] == '+'), sum(1 for l in chrev if l[0] == '-')))
for p in problems:
    print('PROBLEM', p)
print('CHECK', 'OK' if not problems else 'FAILED')
sys.exit(0 if not problems else 1)
