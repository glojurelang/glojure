# Native binary benchmarks

This suite compares binaries compiled by Glojure with binaries compiled by
GraalVM native-image, across many kinds of Clojure code.
It stores the results of a commit as data, and serves a page that compares
the Glojure binary of a commit with a GraalVM binary, or any two of those
data sets with each other, so a later commit can be checked for
regressions.

Every workload is one plain Clojure file.
All of them are compiled together into four binaries, always through
[Gloat](https://github.com/gloathub/gloat):

| Variant | Build |
|---|---|
| `glj` | `gloat -E glj` against a Glojure checkout or commit |
| `graal-O1` | `gloat -E graalvm -O1` |
| `graal-O2` | `gloat -E graalvm -O2` (the native-image default) |
| `graal-O3` | `gloat -E graalvm -O3` |

A binary is run as `<binary> <workload> <arg>`, as a separate process per
run, and measured from the outside, so every engine is treated the same way.

## Running

```
make bench-build              # build the four binaries
make bench-data c=current     # measure the worktree as it is
make bench-data c=<commit>    # measure a commit, store its data set
make bench-serve              # compare stored data sets in the browser
```

The three GraalVM binaries take about six minutes to build.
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
| `BENCH-VARIANTS` | comma separated variants | all |
| `BENCH-RUNS` | timed runs per workload and binary | 10 |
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
`go run ./benchmark/native <build|data|check|serve|machine> -h`.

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
file       ./benchmarks/<commit date>-<commit>.yaml
```

A file is named after the date of the commit and its short hash, so the
files sort in commit order: `20260921-fc83f31.yaml`.
When a tag was measured the tag takes the place of the hash:
`make bench-data c=v0.7.21` writes `20260921-v0.7.21.yaml`.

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

The three GraalVM binaries are kept there too, gzipped, with the key they
were built from:

```
./benchmarks/graalvm/graal-O1.gz
./benchmarks/graalvm/graal-O1.yaml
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
- Runs that cannot be reproduced go to `.cache/bench-native/compare/`
  instead and never reach the data branch: a worktree with uncommitted
  changes under `pkg`, `cmd`, `internal`, `go.mod` or `go.sum`
  (`<commit date>-<commit>-dirty.yaml`, measured again on every call), and
  runs with `BENCH-WORKLOADS`, `BENCH-VARIANTS` or `BENCH-QUICK` set.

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
A data set is not stored when one of the four binaries fails to build.

## Comparing data sets

`make bench-serve` serves a page on `http://127.0.0.1:8642/`.
Pick a data set as the new side and a baseline to compare it with:

- A GraalVM level (`-O1`, `-O2` or `-O3`): the Glojure binary against that
  GraalVM binary, both from the new data set.
  The two were measured in the same run, in interleaved rounds.
  Differences are shown as factors (`3.24x`), and the bars use a log scale
  centered on `1x`.
- Another data set: commit against commit, as percent changes of the
  Glojure binary.

With a single data set the page opens on GraalVM `-O3`.
The data sets are listed by commit date, newest first, and the machine
they were measured on is named once, under the title.

- Overview: the overall difference, counts of slower and faster workloads,
  Glojure against GraalVM, startup, memory and binary size; the difference
  of every workload as a bar; the difference per category; a table that
  sorts and filters; and the workloads that did not run on both sides.
- Select a workload to see every timed run of the four binaries, the
  medians side by side, CPU and memory numbers, and the source.
- Select a category to see only its workloads.

A workload counts as slower or faster when its median and its fastest run
both differ by more than the threshold (10 percent unless changed with the
slider).
The fastest run is the steadiest number on a busy or throttling machine, so
one noisy session does not show up as a regression.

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
   The new source changes all four binaries, so the GraalVM ones are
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

- `protocol-dispatch`: a protocol with implementations does not AOT compile,
  whether through `defrecord` methods, `extend-type` or `extend-protocol`.
  `deftype` does not exist.
- `multimethod-hierarchy`: `(defmulti f identity)` and `(defmulti f class)` do
  not AOT compile ("unsupported function value").
  With `(fn [x] x)` as the dispatch function it compiles, but `derive`
  relationships made at the top level are missing in the binary.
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
