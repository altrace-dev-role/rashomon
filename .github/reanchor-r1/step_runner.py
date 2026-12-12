"""Run one job step under a timeout. Python 3 standard library only. Starts no Go itself.
Usage: python3 -I -B step_runner.py LABEL TIMEOUT_S LOGFILE STEPS_TSV -- CMD [ARG...]
Derived from the Mac package's step.py (sha16 3d1e2824291ae5c4). What is removed: the AC power read,
the free-disk read and /usr/bin/time -l (a hosted runner has no battery, and the job cannot fill its
disk). What is kept: CMD runs in its own process group with its output in LOGFILE; at TIMEOUT_S that
group gets TERM (the step's own children only), then KILL after 10 s; one line is appended to
STEPS_TSV (label, rc, seconds, peak RSS MiB, trip reason); the exit code is the step's rc, 124 on
a timeout trip. Peak RSS is getrusage(RUSAGE_CHILDREN).ru_maxrss of the waited descendants."""
import os, resource, signal, subprocess, sys, time

label, tmo, logf, tsv = sys.argv[1], float(sys.argv[2]), sys.argv[3], sys.argv[4]
cmd = sys.argv[sys.argv.index('--') + 1:]

t0 = time.time()
log = open(logf, 'x')
p = subprocess.Popen(cmd, stdout=log, stderr=subprocess.STDOUT, start_new_session=True)
trip = ''
while p.poll() is None:
    time.sleep(1)
    if time.time() - t0 > tmo:
        trip = 'timeout %ds' % tmo
        try:
            os.killpg(p.pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
        for _ in range(10):
            if p.poll() is not None:
                break
            time.sleep(1)
        if p.poll() is None:
            try:
                os.killpg(p.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            p.wait()
        break
log.close()
rc = 124 if trip else p.returncode
unit = 1048576 if sys.platform == 'darwin' else 1024
rss = '%.0f' % (resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss / unit)
with open(tsv, 'a') as f:
    f.write('%s\t%d\t%.1f\t%s\t%s\n' % (label, rc, time.time() - t0, rss, trip or '-'))
print('STEP %s rc=%d real %.1f s peak RSS %s MiB %s' % (label, rc, time.time() - t0, rss, ('TRIP ' + trip) if trip else ''))
sys.exit(rc)
