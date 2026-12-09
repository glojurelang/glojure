# Native binary benchmarks

This suite compares binaries compiled by Glojure with binaries compiled by
GraalVM native-image, across many kinds of Clojure code.
It stores the results of a commit as data, and serves a page that compares
the Glojure binary of a commit with a GraalVM binary, or any two of those
data sets with each other, so a later commit can be checked for
regressions.

Every workload is one plain Clojure file.
All of them are compiled together into one binary per variant, always
through [Gloat](https://github.com/gloathub/gloat):

| Variant | Build | Measured |
|---|---|---|
| `glj` | `gloat -E glj` against a Glojure checkout or commit | always |
| `graal-O3` | `gloat -E graalvm -O3` | always |
| `graal-O1` | `gloat -E graalvm -O1` | on request |
| `graal-O2` | `gloat -E graalvm -O2` (the native-image default) | on request |

GraalVM `-O3` is the reference: what Glojure is compared with, and the
measure of how fast the machine was in a session.
The other two levels move with it from session to session, so they only
say how the levels of GraalVM compare, at twice the time of a run.
They are measured once per machine instead:

```
make bench-graalvm
```

That times all three levels in one session and stores the times of each
in its file next to the kept binary, `./benchmarks/graalvm/graal-O1.yaml`
and so on, after the record of the build.
The GraalVM binaries do not depend on the Glojure commit, so the page
can compare any data set with `-O1` or `-O2` from those times.
A time is scaled by how fast the machine was for the data set, per
workload: the `-O3` time of the data set over the `-O3` time in
`graal-O3.yaml`.
A binary that is built again loses its times, so run it again when the
workloads or the GraalVM version change.
`BENCH-VARIANTS=glj,graal-O1,graal-O2,graal-O3` still measures all
levels in the run of a data set, and the page then uses those.

A binary is run as `<binary> <workload> <arg>`, as a separate process per
run, and measured from the outside, so every engine is treated the same way.

## Running

```
make bench-build              # build the binaries
make bench-data c=current     # measure the worktree as it is
make bench-data c=<commit>    # measure a commit, store its data set
make bench-compare old=<commit> new=<commit>   # measure two together
make bench-serve              # compare stored data sets in the browser
```

The GraalVM `-O3` binary takes about three minutes to build.
They are cached in `.cache/bench-native/combined/` and only rebuilt when a
workload source, the GraalVM version or Gloat's GraalVM build changes.
The Glojure binary is rebuilt whenever the Glojure commit or its
uncommitted changes under `pkg`, `cmd`, `internal`, `go.mod` or `go.sum`
change, which takes a few seconds.

Settings are `make` variables:

| Variable | Meaning | Default |
|---|---|---|
| `c` | what to measure: `current`, `HEAD`, a tag or a commit | required by `bench-data` |
| `BENCH-WORKLOADS` | regexp matching whole workload names | all |
| `BENCH-VARIANTS` | comma separated variants | `glj,graal-O3` |
| `old`, `new` | the two commits of `bench-compare` | required by `bench-compare` |
| `BENCH-RUNS` | timed runs per workload and binary | `runs` of `config.yaml` |
| `BENCH-CPUS` | CPUs the timed runs are pinned to: `auto`, `all` or a list like `0-3` | `cpus` of `config.yaml` |
| `BENCH-NOISY` | set to measure although a rule of `config.yaml` is broken | unset |
| `BENCH-JOBS` | parallel builds | 1 |
| `BENCH-QUICK` | set to use tiny inputs (smoke test) | unset |
| `BENCH-FORCE` | set to measure a stored commit again | unset |
| `BENCH-GLOAT` | the `gloat` command | the one `make` installs under `.cache/` |
| `BENCH-MACHINE` | machine part of the data branch name | from OS, arch and CPU |
| `BENCH-USER` | user part of the data branch name | `$USER` |
| `BENCH-PORT` | port of `bench-serve` | 8642 |

Examples:

```
make bench-data c=current BENCH-WORKLOADS='fib|map-.*' BENCH-RUNS=5
make bench-data c=current BENCH-QUICK=1 BENCH-VARIANTS=glj   # seconds
make bench-data c=v0.7.20
make bench-build BENCH-JOBS=3
```

`BENCH-WORKLOADS` selects what is run; the binaries always hold every
workload.
`BENCH-JOBS` above 1 makes the first build faster, but the recorded build
times are then inflated.
Gloat needs the `-O` option for its `graalvm` engine (Gloat v0.1.94 or
later).

The runner can also be called directly:
`go run ./benchmark/native <build|data|compare|check|serve|machine> -h`.

## Quiet machine

Timings are only worth comparing when the machine was in the same state
for all of them.
A laptop on a power saving profile that lets a run land on an efficiency
core is easily twice as slow as the same laptop an hour earlier.
So every tester's store has a `config.yaml` with the rules of that
machine, and the harness enforces them.
A store without one gets a copy of `store/config.yaml`:

```yaml
cpus: auto          # auto, all, or a list like 0-3,8
runs: 10            # timed runs per workload and binary
wait: 300           # seconds to wait for the max_* rules
require:
  power: ac
  energy_preference: performance
  platform_profile: performance
  max_load: 1.0
  max_busy: 5
  max_temp: 80
  max_spread: 5
  min_speed: 85
```

- `cpus`: the timed runs are pinned to these CPUs; the builds use all of
  them.
  `auto` is the performance cores of a hybrid CPU
  (`/sys/devices/cpu_core/cpus`) and no pinning elsewhere.
  A pinned Glojure binary sees only those CPUs, which matters for the
  `parallel` workload.
- `power`, `energy_preference`, `platform_profile`, `governor`: checked
  once, before anything is built.
  The harness does not change them.
  `powerprofilesctl set performance` sets the platform profile and, where
  the `intel_pstate` or `amd_pstate` driver runs the CPUs, their energy
  performance preference; the governor stays `powersave` there, and that
  is fine.
  With other drivers require `governor: performance` instead
  (`sudo cpupower frequency-set -g performance`).
- `max_load`: the 1 minute load average, before the builds and again
  before timing starts.
  The second check is also the cool down after the GraalVM builds.
- `max_busy`: the percent of all CPUs that other processes use, sampled
  before each workload.
- `max_temp`: the CPU package temperature in C, before each workload.
- `max_spread`: the standard deviation of a workload's wall times in
  percent of the median.
  A workload above it is measured again, up to two more times, and the
  calmer attempt is kept.
  Runs shorter than 50 ms are not judged.
- `min_speed`: before a workload is measured again, the measured CPUs
  are kept busy for a moment and their frequency is compared with what
  they reached that way when timing started, in percent.
  Firmware that throttles the CPUs after a hot stretch keeps them slow
  for most of a minute, with a normal temperature and no other process
  to blame; measuring again before that ends is wasted.

Remove a rule to not enforce it; an unknown key is an error.
For a `max_*` rule that is not met the harness waits up to `wait` seconds.
A rule that is still broken then ends the run, and nothing is stored.

Where the LocalSearch file indexer of GNOME is installed, `make bench-data`,
`bench-compare` and `bench-graalvm` run under `localsearch inhibit --`,
which pauses it until the command ends.
The builds write thousands of files, and an indexer that wakes up for
them competes with the timed runs.
`BENCH-NOISY=1` measures anyway: the broken rules are listed in the data
set, which gets `noisy: true` and a chip on the page.
`BENCH-QUICK` runs never refuse.
The rules can only be read on Linux; a value that cannot be read is
reported and not checked.

Each data set records the pinned CPUs, the rules, and what the machine was
like under `meta.conditions`: power source, governor, energy preference,
platform profile, turbo, load average, temperature, the CPU use of others
and the time spent waiting.

Every session also writes a log in the store, named by its
`meta.session` and what was measured, like
`log/20261206T163653Z-v0.7.21.log`
(`.cache/bench-native/compare/log/` for runs that are not stored).
It has a line for every check of a rule, every wait and every timed run,
each with the three load averages, the package temperature and the
frequency of the measured CPUs at that moment.
That is the place to look when a data set comes out unlike the others.

### Two commits in one session

Even a quiet machine drifts over an hour, so the surest comparison
measures both commits together:

```
make bench-compare old=v0.7.25 new=current
```

It builds a Glojure binary for each commit and times them in the same
rounds as the GraalVM binary: old Glojure, new Glojure, `-O3`, starting
one further each round.
Both data sets are written as `bench-data` with `BENCH-FORCE=1` would, the
GraalVM numbers shared, with the same `meta.session`.
The page shows such a pair as measured together.

## What is measured

For every workload and variant:

- Correct output.
  The first run is compared with the expected output in `manifest.yaml`,
  and a workload with wrong output is not timed.
  That run also serves as the warm-up.
- Wall time of `BENCH-RUNS` runs: every raw sample, plus min, median, p95 and
  standard deviation.
  Each round runs every variant once, and the starting variant rotates between
  rounds, so drift from heat or background load is spread over all variants.
- User and system CPU time, and the ratio of CPU time to wall time.
  Above 1.00 means more than one core was busy, which for these single
  threaded programs is mostly a concurrent garbage collector.
- Peak resident memory.

Binary size and build time are recorded once per variant.

The `hello` workload does nothing, so its numbers are the startup time and
startup memory of each binary.
That includes loading the namespaces of all workloads, in the same way for
every engine.

Standard output goes to the null device during timed runs.

## Data sets

`make bench-data` stores one YAML file per measured commit.
The files do not live on the code branch.
Each person and machine has a data branch, checked out as a git worktree in
`./benchmarks/`:

```
branch     benchmarks/<user>/<machine>
directory  ./benchmarks/
file       ./benchmarks/<commit date>T<commit time>-<commit>.yaml
```

A file is named after the date and time of the commit and its short hash,
so the files sort in commit order: `20260921T1908-fc83f31.yaml`.
When a tag was measured the tag takes the place of the hash:
`make bench-data c=v0.7.21` writes `20260921T1908-v0.7.21.yaml`.

`make bench-data` and `make bench-serve` create that directory when it is
missing (`benchmark/native/bin/bench-worktree`):

- the branch exists, here or on a remote: it is checked out
- the branch is checked out in another worktree of the repository:
  `./benchmarks` becomes a symlink to it, so all worktrees share the data
- otherwise a new branch without history is started

`<user>` is `$USER` unless `BENCH-USER` is set.
The machine name is built from the OS, the architecture and the CPU model
(never the hostname).
Timings from different machines cannot be compared, which is why there is
no CI job for this, and why the page only lists the data sets of the
machine it runs on.

The suite only writes files there.
Committing and pushing them is done by hand, for the commits worth keeping
as reference points:

```
git -C benchmarks add .
git -C benchmarks commit -m 'Add data for <commit>'
```

A new data branch has a `.gitignore` holding `!/*.yaml`, so a personal
ignore file cannot hide the data sets.
The data branches of other people for the same machine name are read
straight from git by `make bench-serve`, local or remote-tracking, so
`git fetch` is all it takes to see them.

The GraalVM binaries are kept there too, gzipped, with the key they
were built from:

```
./benchmarks/graalvm/graal-O3.gz
./benchmarks/graalvm/graal-O3.yaml
```

A checkout with an empty cache unpacks them instead of building them, as
long as the workload sources, the GraalVM version and Gloat's GraalVM build
are the same.
When one of those changes the binaries are built again and the kept files
are replaced, which adds about 40 MB to the data branch per commit of them.
The Glojure binary is not kept: it differs per commit and builds in
seconds.

`make realclean` removes `./benchmarks/` and prunes the worktree list.
The data branch and its commits stay, and the next bench target checks it
out again; files that were not committed there are lost.

What `make bench-data` measures is named by `c`, which is required:

| Call | Measures |
|---|---|
| `c=current` | the worktree, with its uncommitted changes |
| `c=HEAD` | the current commit |
| `c=<tag>` | a release, for example `c=v0.7.21` |
| `c=<commit>` | any commit hash or branch |

Without `c`, or with a value that is not a commit, those options are
printed and nothing is built or measured.

- The source of a commit is extracted with `git archive` into
  `.cache/bench-native/src/<commit>/` and the Glojure binary is built
  against it.
  The workloads and the manifest always come from the current worktree, so
  every data set runs the same programs and commits older than this suite
  can be measured.
- `c=current` with a clean worktree is the same as `c=HEAD`.
- A stored commit is reused, committed or not; set `BENCH-FORCE=1` to
  measure it again.
  A stored set whose workloads are not those of the manifest is measured
  again without that.
- Runs that cannot be reproduced go to `.cache/bench-native/compare/`
  instead and never reach the data branch: a worktree with uncommitted
  changes under `pkg`, `cmd`, `internal`, `go.mod` or `go.sum`
  (`<commit date>-<commit>-dirty.yaml`, measured again on every call), and
  runs with `BENCH-WORKLOADS` or `BENCH-QUICK` set, or with a
  `BENCH-VARIANTS` that leaves out `glj` or `graal-O3`.

A file holds the metadata of the run (Glojure commit, Gloat, Go and GraalVM
versions, CPU, kernel, date, run count), the size and build time of each
binary and, per workload and variant, the summary values and the raw
samples.
Times are milliseconds, memory is KB.
The files are read and written with `go.yaml.in/yaml/v4` (`Load` and `Dump`).
The manifest is loaded strictly, so a mistyped key is an error.

At the end `make bench-data` prints the Glojure and GraalVM `-O3` medians of
every workload, so a run is useful without the page.
A variant that failed shows the kind of failure there, as in `build!`.

Before the Glojure binary is built, the `glj` of that same checkout is
built with `gloat --glj-build`.
Gloat generates code with that `glj`; without it Gloat falls back to its
own pinned release, whose generated code need not match the runtime being
linked.
A data set is not stored when one of its binaries fails to build.

## Comparing data sets

`make bench-serve` serves a page on `http://127.0.0.1:8642/`.
Each of the two selectors, Baseline and New, takes a data set or, with
"Show GraalVM" checked, a GraalVM level:

- A GraalVM level on one side: that GraalVM binary against the Glojure
  binary of the data set selected on the other side.
  With levels on both sides, those two GraalVM binaries of the data set
  that was selected last are compared.
  `-O3` is from the same run, measured in interleaved rounds.
  `-O1` and `-O2` are from the run too where it measured them, and else
  from `make bench-graalvm`, scaled by the `-O3` times (a chip says so).
  Differences are shown as factors (`3.24x`), and the bars use a log scale
  centered on `1x`.
- Two data sets: commit against commit, as percent changes of the
  Glojure binary.

Only stored data sets are listed; a run that is not stored (see above)
prints its table and stays in the cache.

With a single data set the page opens on GraalVM `-O3`.
The data sets are listed by commit date, newest first, and the machine
they were measured on is named once, under the title.

- Overview: the overall difference, counts of slower and faster workloads,
  Glojure against GraalVM, startup, memory and binary size; the difference
  of every workload as a bar; the difference per category; a table that
  sorts and filters; and the workloads that did not run on both sides.
- Select a workload to see every timed run of each binary, the
  medians side by side, CPU and memory numbers, and the source.
- Select a category to see only its workloads.

A workload counts as slower or faster when its median and its fastest run
both differ by more than the threshold (10 percent unless changed with the
slider).
The fastest run is the steadiest number on a busy or throttling machine, so
one noisy session does not show up as a regression.

Two data sets that were not measured in one session saw different
machines.
The GraalVM binaries are the same in both, so the change of their times is
the change of the machine: per workload, the new GraalVM median over the
old one (the geometric mean over the levels that both data sets have).
For such a pair the page multiplies the old Glojure times by that factor
before anything is judged or drawn, when the factor of the whole pair is
more than 3% away from 1.
Below that the correction would add more noise than it removes.
The chip under the title shows the factor of the whole pair and switches
between the normalized times and the times as measured (`n=on` or `n=off`
in the URL).
The correction is only as good as the runs it comes from, so
`make bench-compare` remains the better answer.

The view, the baseline, the data set and the threshold are in the URL, so
a view can be bookmarked and the Back button works.
The selections, the table sorting and the filter are also remembered in
the browser (`localStorage`), for visits without them in the URL.

The comparison itself is a WebAssembly component written in YAMLScript,
`web/compare.ys`.
Gloat compiles it (`gloat -t js`), which `bench-serve` does on start when
the file changed.
The component gets the YAML text of the two data sets and returns the HTML
of a view; `web/app.js` only fetches text and handles the controls.
The page uses no external assets.

## Publishing the page

`make bench-site` writes the page as static files to `doc/benchmark/`,
and `make publish` (in the top `Makefile`) pushes all of `doc/` to the
`gh-pages` branch that GitHub Pages serves.
The data sets are not part of the site.
The published page fetches them from one data branch on GitHub when it is
viewed (`BENCH-SITE-REPO` and `BENCH-SITE-BRANCH` in the `Makefile`), so a
new data set shows up as soon as its branch is pushed, without publishing
the site again.
GitHub may serve the old list for a few minutes.

A static page cannot list the files of a branch, so the data branch keeps
an `index.json` next to its data sets.
`make bench-data` updates it, `make commit` in `./benchmarks` refreshes it
before committing, and `make bench-index` writes it on demand (after
removing a data set by hand, for example).

For a release: tag it, run `make bench-data c=<tag>`, then commit and
push in `./benchmarks`.

## Adding a workload

1. Add `workloads/<name>.clj`:

   ```clojure
   (ns bench.<name>)

   ;; Category: what this exercises.

   (defn run [n] ...)   ; returns a small deterministic value

   (defn -main [& args]
     (println (run (parse-long (first args)))))
   ```

   It must be plain Clojure that both engines compile unchanged: no reader
   conditionals, no Glojure-only forms, no work at the top level.
   Avoid reflective Java calls (for example `Math/min` on a boxed number):
   the GraalVM binary cannot resolve them at run time.
   Fold everything the workload computes into the returned value, so wrong
   answers are caught and the work cannot be optimized away.
2. Add an entry to `manifest.yaml`.
   Pick `arg` so the Glojure binary runs for roughly half a second to a
   second, and `quick_arg` so it runs for a few milliseconds.
   Take `expected` and `quick_expected` from JVM Clojure, which is the
   reference (the GraalVM binary prints the same).
   For large outputs use `sha256:` followed by the SHA-256 of the output.
3. Run `make bench-data c=current BENCH-WORKLOADS=<name>` to check it,
   then build new data sets with `make bench-data c=<commit>`.
   The new source changes every binary, so the GraalVM ones are
   rebuilt.

## Failing workloads

Nothing is skipped: every workload is built and run for every engine, and
a failure is recorded in the data set instead of a time.
Each variant of a workload has a `status`, which is `ok` or the error
text, and for a failure a `failure` kind:

| `failure` | Meaning |
|---|---|
| `build` | the workload, or the whole binary, does not compile |
| `run` | the run exits with an error, mostly a panic |
| `output` | the run prints something else than `expected` |
| `timeout` | the run takes longer than the `-timeout` flag allows |

One workload that does not compile would break the combined binary.
When a build fails, the suite builds halves of the workload list until it
has found the workloads that do not compile, builds the binary without
them, and records them as `build` failures.
This costs a dozen extra builds per failing workload, once per binary.
When not even an empty binary builds, the binary itself has failed and the
data set is not stored.

The page marks a workload that fails for Glojure as failing, or as broken
or fixed when the other side differs, and its Status section shows the
kind of failure and the error text.
So when Glojure cannot build or run something, keep the workload: the gap
stays visible, and the page shows the commit that closes it.

## Glojure gaps found by this suite

These surfaced while writing the workloads (Glojure v0.7.21, Gloat v0.1.94).
The first two are recorded as failing workloads, the next two fail only in
some binaries, and the others were worked around in the workload source.

- `protocol-dispatch`: a protocol with implementations did not AOT compile,
  whether through `defrecord` methods, `extend-type` or `extend-protocol`.
  Fixed after v0.7.26: `defrecord` turns its protocol methods into an
  `extend` of the record type.
  What remains: a `recur` to the head of such a method must pass the
  record too, and `deftype` does not exist.
- `multimethod-hierarchy`: `(defmulti f identity)` and `(defmulti f class)`
  did not AOT compile ("unsupported function value").
  With `(fn [x] x)` as the dispatch function it compiled, but `derive`
  relationships made at the top level were missing in the binary.
  Both fixed after v0.7.26.
- `reduce-kv`: panics in Gloat binaries with
  `unbound var clojure.core.protocols/kv-reduce`.
  It works in the `glj` interpreter.
  `reduce` and `into` over a string fail the same way (`coll-reduce`), so
  `str-chars` leaves them out.
  Both work when the binary also holds certain other workloads, which is
  the case in the suite's binary, so `reduce-kv` passes there.
- `set-algebra`: there is no `clojure.set` namespace before v0.7.23, so it
  is a `build` failure in the data sets of older commits.
- `aget` takes time proportional to the length of the array, so
  `array-ops` runs many rounds over small arrays.
- The `partition-all` transducer fails with
  `Unable to convert: int64 to Object[]`.
- `sequence` with a transducer fails with
  `unable to resolve host form: clojure.lang.RT.chunkIteratorSeq`.
- `clojure.string/split` keeps a trailing empty string that Clojure drops.
