// Page of `make bench-serve`.
//
// The comparison itself (parsing, statistics, verdicts, chart geometry)
// is the WebAssembly component compiled from compare.ys. This file only
// fetches text, hands it over, puts the returned HTML on the page and
// handles the controls.

'use strict';

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

// The GraalVM binaries. One of these on a side means: that binary of
// the data set of the other side, compared with its Glojure binary. On
// both sides they are two binaries of the data set last selected.
const levels = {
  'graal-O1': 'GraalVM -O1',
  'graal-O2': 'GraalVM -O2',
  'graal-O3': 'GraalVM -O3',
};
const isLevel = id => Object.hasOwn(levels, id);

// The GraalVM levels that a data set can be compared with: those it
// measured (a listing from before that was recorded has them all) and
// those of the GraalVM times of the machine.
let lentLevels = [];
function levelsOf(id) {
  const set = state.sets.find(s => s.id === id);
  const own = set && set.levels ? set.levels : Object.keys(levels);
  return Object.keys(levels).filter(
    id => own.includes(id) || lentLevels.includes(id));
}

const state = {
  sets: [],          // index.json
  old: '',           // baseline: a data set id or a GraalVM level
  new: '',           // the same for the new side
  set: '',           // the data set when both sides are levels
  threshold: 10,     // percent
  norm: 'auto',      // correct for machine speed: auto, on or off
  graal: false,      // list the GraalVM levels in the selectors
  view: 'overview',  // overview, w:<workload> or c:<category>
  filter: '',
  sort: null,        // {column, down}
};
const loaded = {old: null, new: null};
const texts = new Map();
let engine = null;

// --- Engine -----------------------------------------------------------

function call(name, ...args) {
  const result = engine[name](...args);
  if (!result.ok) throw new Error(`${name}: ${result.error}`);
  return result.value;
}

// Local branches are served here. The published page fetches the files
// from GitHub using the URLs in site.json.
let source = {};
let branch = '';
function dataURL(name) {
  if (source.data) return source.data + name;
  const query = branch ? `?${new URLSearchParams({branch})}` : '';
  return `data/${name}${query}`;
}

function configureBranches(site) {
  const url = new URL(location.href);
  const alternatives = site.branches || [];
  source = alternatives.find(s => s.name === url.searchParams.get('branch'))
    || site;
  branch = source === site ? '' : source.name;
  if (!alternatives.length) return;
  const select = $('#branch');
  for (const item of [site, ...alternatives]) {
    const label = item.name?.replace(/^benchmarks\//, '') || 'Current machine';
    const value = item === site ? '' : item.name;
    select.add(new Option(label, value));
  }
  select.value = branch;
  $('#branch-picker').hidden = false;
  select.addEventListener('change', () => {
    const next = new URL(location.href);
    if (select.value) next.searchParams.set('branch', select.value);
    else next.searchParams.delete('branch');
    const comparison = new URLSearchParams(next.hash.slice(1));
    comparison.delete('n');
    next.hash = comparison.toString();
    location.assign(next);
  });
}

async function fetchText(url, fresh) {
  // The list of data sets changes, so the browser must not reuse an old
  // copy of it (or of a "not found" answer).
  const response = await fetch(url, fresh ? {cache: "no-cache"} : {});
  if (!response.ok) throw new Error(`${url}: ${response.status}`);
  return response.text();
}

// A browser has no file system, and the YAMLScript runtime asks for the
// working directory while it starts. Go finds it by looking at ".", so
// that and "/" exist as empty directories and nothing else does.
function browserShims() {
  const dir = {
    dev: 0, ino: 1, mode: 0o40755, nlink: 1, uid: 0, gid: 0, rdev: 0,
    size: 0, blksize: 4096, blocks: 0, atimeMs: 0, mtimeMs: 0, ctimeMs: 0,
    isDirectory: () => true,
  };
  const stat = (path, callback) => {
    if (path === '.' || path === '/') return callback(null, dir);
    const error = new Error('no such file or directory');
    error.code = 'ENOENT';
    callback(error);
  };
  globalThis.fs.stat = stat;
  globalThis.fs.lstat = stat;
  globalThis.process.cwd = () => '/';
}

// Fetch the component with a progress bar; it is tens of megabytes.
async function loadEngine() {
  const response = await fetch('compare.wasm');
  if (!response.ok) throw new Error(`compare.wasm: ${response.status}`);
  const total = Number(response.headers.get('Content-Length')) || 0;
  const reader = response.body.getReader();
  const chunks = [];
  let size = 0;
  for (;;) {
    const {done, value} = await reader.read();
    if (done) break;
    chunks.push(value);
    size += value.length;
    if (total) $('#boot-bar').style.width = `${(size / total) * 100}%`;
  }
  const bytes = new Uint8Array(size);
  let at = 0;
  for (const chunk of chunks) {
    bytes.set(chunk, at);
    at += chunk.length;
  }
  $('#boot-text').textContent = 'Starting the comparison engine';
  browserShims();
  const go = new Go();
  const ready = new Promise(resolve => {
    addEventListener('gloat-ready', resolve, {once: true});
  });
  const {instance} = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance);
  if (!globalThis.gloat) await ready;
  engine = globalThis.gloat.exports;
}

// --- State in the URL -------------------------------------------------

function relatedSelection(id) {
  if (isLevel(id) || state.sets.some(set => set.id === id)) return id;
  // The filename stem identifies the same release or commit across
  // machines. The user and machine prefix belongs to the source branch.
  const separator = id?.lastIndexOf('~') ?? -1;
  if (separator < 0) return null;
  const stem = id.slice(separator);
  return state.sets.find(set => !set.dirty && set.id.endsWith(stem))?.id;
}

function readHash() {
  const params = new URLSearchParams(location.hash.slice(1));
  const old = relatedSelection(params.get('old'));
  const next = relatedSelection(params.get('new'));
  // If only one side matches, avoid using it again as the fallback.
  pick(old || (next === state.old ? state.new : null),
    next || (old === state.new ? state.old : null), params.get('t'),
    relatedSelection(params.get('set')));
  const norm = params.get('n');
  state.norm = norm === 'on' || norm === 'off' ? norm : 'auto';
  state.view = params.get('v') || 'overview';
}

// Take over the selections that are valid; a data set that is no longer
// listed is ignored.
function pick(old, set, threshold, kept) {
  const known = id => state.sets.some(s => s.id === id);
  if (known(old) || isLevel(old)) state.old = old;
  if (known(set) || isLevel(set)) state.new = set;
  if (known(kept)) state.set = kept;
  const t = Number(threshold);
  if (t >= 1 && t <= 50) state.threshold = t;
}

function writeHash(push) {
  const params = new URLSearchParams({
    old: state.old, new: state.new, t: state.threshold, v: state.view,
  });
  if (isLevel(state.old) && isLevel(state.new)) {
    params.set('set', state.set);
  }
  // The choice belongs to this pair of data sets, so it is not saved.
  if (state.norm !== 'auto') params.set('n', state.norm);
  save();
  const url = `#${params}`;
  if (url === location.hash) return;
  if (push) history.pushState(null, '', url);
  else history.replaceState(null, '', url);
}

// --- Remembered selections --------------------------------------------

// The selections are kept in the browser, so a visit without them in the
// URL starts where the last one ended. The view is not kept.
function save() {
  const {old, threshold, sort, filter, graal} = state;
  try {
    localStorage.setItem('bench-state', JSON.stringify(
      {branch, old, new: state.new, set: state.set, threshold, sort, filter,
        graal}));
  } catch {
    // The selections then last until the page is closed.
  }
}

function restore() {
  let saved;
  try {
    saved = JSON.parse(localStorage.getItem('bench-state'));
  } catch {
    return;
  }
  if (!saved || typeof saved !== 'object') return;
  if ((saved.branch || '') === branch) {
    pick(saved.old, saved.new, saved.threshold, saved.set);
  }
  if (typeof saved.filter === 'string') state.filter = saved.filter;
  state.graal = Boolean(saved.graal);
  const sort = saved.sort;
  if (sort && Number.isInteger(sort.column) && sort.column >= 0) {
    state.sort = {column: sort.column, down: Boolean(sort.down)};
  }
}

// --- Controls ---------------------------------------------------------

// A data set is named by its version when a tag was measured. Anything
// added to the end of its file name, like -A for a second run, is kept.
function setName(set) {
  const name = (set.version || set.commit) + (set.dirty ? '-dirty' : '');
  const stem = set.id.split('~').pop().replace(/^\d{8}T\d{4}-/, '');
  return stem.startsWith(`${name}-`) ? stem : name;
}

function setLabel(set) {
  const tags = [];
  if (set.quick) tags.push('quick');
  if (set.partial) tags.push('partial');
  const when = (set.committed || set.date).slice(0, 10);
  const name = setName(set);
  const subject = set.subject.length > 44
    ? `${set.subject.slice(0, 43)}...` : set.subject;
  return `${name}  ${when}  ${subject}` +
    (tags.length ? `  [${tags.join(', ')}]` : '');
}

// One group per user, in the order of the newest commit of each. Both
// selectors can also list the GraalVM binaries, in their level group.
const levelGroups = {
  old: document.createElement('optgroup'),
  new: document.createElement('optgroup'),
};
const sideNames = {old: 'Baseline', new: 'New'};

// The data set that is shown when a side is a GraalVM level.
function subject() {
  if (!isLevel(state.new)) return state.new;
  if (!isLevel(state.old)) return state.old;
  return state.set;
}

function fillSelects() {
  for (const side of ['old', 'new']) {
    const select = $(`#${side}`);
    select.textContent = '';
    const groups = new Map();
    for (const set of state.sets) {
      if (!groups.has(set.group)) {
        const group = document.createElement('optgroup');
        group.label = set.group;
        groups.set(set.group, group);
        select.append(group);
      }
      const option = document.createElement('option');
      option.value = set.id;
      option.textContent = setLabel(set);
      groups.get(set.group).append(option);
    }
  }
}

// Each side offers the GraalVM levels of the data set it would show:
// that of the other side, or the one last selected when the other side
// is a level too. A level that the data set lacks falls back to -O3,
// which every full data set has.
function fillLevels() {
  const both = isLevel(state.old) && isLevel(state.new);
  if (!both) state.set = subject();
  else if (!state.sets.some(s => s.id === state.set)) {
    state.set = state.sets[0].id;
  }
  const offered = levelsOf(subject());
  for (const side of ['old', 'new']) {
    if (isLevel(state[side]) && !offered.includes(state[side]) &&
        offered.includes('graal-O3')) {
      state[side] = 'graal-O3';
    }
  }
  // The levels are listed when the checkbox asks for them, and always
  // when one of them is selected.
  if (isLevel(state.old) || isLevel(state.new)) state.graal = true;
  $('#graal').checked = state.graal;
  for (const [side, other] of [['old', 'new'], ['new', 'old']]) {
    const group = levelGroups[side];
    const kept = isLevel(state[other]);
    const from = state.sets.find(
      s => s.id === (kept ? state.set : state[other]));
    group.label = kept
      ? `GraalVM, of ${setName(from)}`
      : `GraalVM, same data set as ${sideNames[other]}`;
    group.textContent = '';
    for (const id of levelsOf(from.id)) {
      const option = document.createElement('option');
      option.value = id;
      option.textContent = levels[id];
      group.append(option);
    }
    if (state.graal) $(`#${side}`).prepend(group);
    else group.remove();
  }
}

// The newest data set of this user against the one before it, full runs
// first. With a single data set that is Glojure against GraalVM -O3.
function defaults() {
  const own = state.sets.filter(s => s.own);
  const mine = own.length ? own : state.sets;
  const full = mine.filter(s => !s.quick && !s.partial);
  const pool = full.length ? full : mine;
  const newest = pool[0];
  const before = pool.find(s => s !== newest);
  if (!before) {
    state.new = newest.id;
    state.old = 'graal-O3';
    return;
  }
  // Uncommitted work is the newer side of its own commit, whenever the
  // two were measured.
  const flip = before.dirty && !newest.dirty &&
    before.commit === newest.commit;
  state.new = (flip ? before : newest).id;
  state.old = (flip ? newest : before).id;
}

function syncControls() {
  fillLevels();
  $('#old').value = state.old;
  $('#new').value = state.new;
  $('#thr').value = state.threshold;
  $('#thr-out').textContent = `${state.threshold}%`;
  const set = state.sets.find(s => s.id === subject());
  const text = set
    ? `${set.cpu}, ${set.cores} cores (${set.machine})` : "";
  const where = $("#machine");
  where.title = text;
  where.textContent = "";
  const url = set && (set.url || source.url);
  if (url) {
    const link = document.createElement("a");
    link.href = url;
    link.title = `${text} (Data branch on GitHub)`;
    link.textContent = text;
    where.append(link);
  } else where.textContent = text;
}

function applyTheme(theme) {
  if (theme) document.documentElement.dataset.theme = theme;
  else delete document.documentElement.dataset.theme;
}

function storedTheme() {
  try {
    return localStorage.getItem('bench-theme') || '';
  } catch {
    return '';
  }
}

function toggleTheme() {
  const dark = document.documentElement.dataset.theme
    ? document.documentElement.dataset.theme === 'dark'
    : matchMedia('(prefers-color-scheme: dark)').matches;
  const theme = dark ? 'light' : 'dark';
  applyTheme(theme);
  try {
    localStorage.setItem('bench-theme', theme);
  } catch {
    // The choice then lasts until the page is closed.
  }
}

// --- Rendering --------------------------------------------------------

function dataFile(id) {
  const set = state.sets.find(s => s.id === id);
  return dataURL(set && set.file
    ? encodeURIComponent(set.file) : `${encodeURIComponent(id)}.yaml`);
}

// With a GraalVM level on a side, both sides are one data set and the
// engine reads each side from the binary selected for it.
async function loadSides() {
  const level = isLevel(state.old) || isLevel(state.new);
  call('set-base', isLevel(state.old) ? state.old : 'glj');
  call('set-top', isLevel(state.new) ? state.new : 'glj');
  call('set-norm', state.norm);
  for (const side of ['old', 'new']) {
    const id = level ? subject() : state[side];
    if (loaded[side] === id) continue;
    if (!texts.has(id)) {
      texts.set(id, await fetchText(dataFile(id)));
    }
    call('load-side', side, texts.get(id));
    loaded[side] = id;
  }
}

function viewHTML() {
  const [kind, ...rest] = state.view.split(':');
  const name = rest.join(':');
  if (kind === 'w') return call('view-workload', name, state.threshold);
  if (kind === 'c') return call('view-category', name, state.threshold);
  return call('view-overview', state.threshold);
}

let shown = '';

async function render() {
  try {
    await loadSides();
    $('#settings').innerHTML = call('view-header', state.threshold);
    $('#view').innerHTML = viewHTML();
  } catch (error) {
    showError(error);
    return;
  }
  const name = id => setName(state.sets.find(s => s.id === id));
  const binary = id => isLevel(id) ? levels[id] : 'Glojure';
  // Two binaries of one data set are named after the data set.
  const names = isLevel(state.old) || isLevel(state.new)
    ? [`${name(subject())} ${binary(state.new)}`, binary(state.old)]
    : [name(state.old), name(state.new)];
  const what = state.view === 'overview' ? '' : `${state.view.slice(2)}: `;
  document.title = `${what}${names[0]} vs ${names[1]} - Glojure benchmarks`;
  for (const pre of $$('pre[data-src]')) showSource(pre);
  applySort();
  const filter = $('.filter');
  if (filter) {
    filter.value = state.filter;
    applyFilter();
  }
  if (shown !== state.view) scrollTo(0, 0);
  shown = state.view;
}

function showError(error) {
  const box = document.createElement('pre');
  box.className = 'error';
  box.textContent = String(error && error.message || error);
  $('#view').replaceChildren(box);
}

async function showSource(pre) {
  try {
    pre.textContent =
      await fetchText(`src/${encodeURIComponent(pre.dataset.src)}.clj`);
  } catch (error) {
    pre.textContent = `Source not available (${error.message}).`;
  }
}

function go(view) {
  state.view = view;
  writeHash(true);
  render();
}

// --- Table: sort and filter -------------------------------------------

function applyFilter() {
  const words = state.filter.toLowerCase().split(/\s+/).filter(Boolean);
  const rows = $$('table.sortable tbody tr');
  let visible = 0;
  for (const row of rows) {
    const text = row.textContent.toLowerCase();
    const show = words.every(word => text.includes(word));
    row.hidden = !show;
    if (show) visible++;
  }
  const count = $('.count');
  if (count) {
    count.textContent = visible === rows.length
      ? `${rows.length} workloads`
      : `${visible} of ${rows.length} workloads`;
  }
}

function applySort() {
  const table = $('table.sortable');
  if (!table || !state.sort) return;
  const {column, down} = state.sort;
  const head = $$('thead th', table);
  // The two kinds of comparison have different columns.
  if (!head[column] || !head[column].dataset.sort) return;
  const numeric = head[column].dataset.sort === 'num';
  const key = row => row.children[column].dataset.v;
  const body = $('tbody', table);
  const rows = $$('tr', body);
  rows.sort((a, b) => {
    const [x, y] = [key(a), key(b)];
    // Rows without a value stay at the end in both directions.
    if (x === '' || y === '') return (x === '') - (y === '');
    const order = numeric ? Number(x) - Number(y) : x.localeCompare(y);
    return down ? -order : order;
  });
  body.append(...rows);
  head.forEach((th, i) => {
    if (i === column) {
      th.setAttribute('aria-sort', down ? 'descending' : 'ascending');
    } else {
      th.removeAttribute('aria-sort');
    }
  });
}

// --- Tooltip ----------------------------------------------------------

function showTip(target, x, y) {
  const tip = $('#tip');
  const [title, ...lines] = target.dataset.tip.split('|');
  tip.textContent = '';
  const head = document.createElement('b');
  head.textContent = title;
  tip.append(head);
  for (const line of lines) {
    const span = document.createElement('span');
    span.textContent = line;
    tip.append(span);
  }
  tip.hidden = false;
  const box = tip.getBoundingClientRect();
  const left = Math.min(x + 14, innerWidth - box.width - 8);
  const top = y + 18 + box.height > innerHeight ? y - box.height - 10 : y + 18;
  tip.style.left = `${Math.max(8, left)}px`;
  tip.style.top = `${Math.max(8, top)}px`;
}

function hideTip() {
  $('#tip').hidden = true;
}

// --- Events -----------------------------------------------------------

function wire() {
  document.addEventListener('click', event => {
    const sorter = event.target.closest('th[data-sort]');
    if (sorter) {
      const column = [...sorter.parentNode.children].indexOf(sorter);
      const same = state.sort && state.sort.column === column;
      // Numbers start with the largest, which is where the news is.
      const down = same ? !state.sort.down : sorter.dataset.sort === 'num';
      state.sort = {column, down};
      applySort();
      save();
      return;
    }
    const norm = event.target.closest('[data-norm]');
    if (norm) {
      event.preventDefault();
      hideTip();
      state.norm = norm.dataset.norm;
      writeHash(true);
      render();
      return;
    }
    const link = event.target.closest('[data-view]');
    if (link) {
      event.preventDefault();
      hideTip();
      go(link.dataset.view);
    }
  });

  document.addEventListener('input', event => {
    if (event.target.matches('.filter')) {
      state.filter = event.target.value;
      applyFilter();
      save();
    }
  });

  for (const side of ['old', 'new']) {
    $(`#${side}`).addEventListener('change', event => {
      state[side] = event.target.value;
      state.norm = 'auto';
      syncControls();
      writeHash(true);
      render();
    });
  }
  $('#graal').addEventListener('change', event => {
    state.graal = event.target.checked;
    if (!state.graal && (isLevel(state.old) || isLevel(state.new))) {
      // The data set that was shown becomes the new side, and the newest
      // other one the baseline, if there is one.
      const keep = subject();
      const other = state.sets.find(s => s.id !== keep);
      if (other) {
        state.new = keep;
        state.old = other.id;
        state.norm = 'auto';
      }
    }
    syncControls();
    save();
    writeHash(true);
    render();
  });
  $('#swap').addEventListener('click', () => {
    [state.old, state.new] = [state.new, state.old];
    state.norm = 'auto';
    syncControls();
    writeHash(true);
    render();
  });
  let pending = 0;
  $('#thr').addEventListener('input', event => {
    state.threshold = Number(event.target.value);
    $('#thr-out').textContent = `${state.threshold}%`;
    clearTimeout(pending);
    pending = setTimeout(() => {
      writeHash(false);
      render();
    }, 60);
  });
  $('#theme').addEventListener('click', toggleTheme);

  addEventListener('hashchange', () => {
    readHash();
    syncControls();
    save();
    render();
  });

  document.addEventListener('mousemove', event => {
    const target = event.target.closest && event.target.closest('[data-tip]');
    if (target) showTip(target, event.clientX, event.clientY);
    else hideTip();
  });
  document.addEventListener('focusin', event => {
    const target = event.target.closest('[data-tip]');
    if (!target) return;
    const box = target.getBoundingClientRect();
    showTip(target, box.left, box.bottom - 12);
  });
  document.addEventListener('focusout', hideTip);
  document.addEventListener('scroll', hideTip, {passive: true});

  document.addEventListener('keydown', event => {
    const typing = event.target.matches('input, select, textarea');
    if (event.key === '/' && !typing && $('.filter')) {
      event.preventDefault();
      $('.filter').focus();
    } else if (event.key === 'Escape') {
      if (typing) event.target.blur();
      else if (state.view !== 'overview') go('overview');
    }
  });
}

// --- Start ------------------------------------------------------------

async function start() {
  applyTheme(storedTheme());
  try {
    let site = {};
    try {
      site = JSON.parse(await fetchText("site.json", true));
    } catch (error) {
      // The page can still use the default local data routes.
    }
    configureBranches(site);
    state.sets = JSON.parse(await fetchText(dataURL("index.json"), true));
    if (!state.sets.length) {
      $('#view').innerHTML = "<div class='boot'><p>No data sets yet. " +
        'Run <code>make bench-data c=current</code> for the worktree, ' +
        'or <code>make bench-data c=&lt;commit&gt;</code> for a commit, ' +
        'then reload.</p></div>';
      return;
    }
    await loadEngine();
    call('load-manifest', await fetchText('manifest.yaml'));
    for (const id of Object.keys(levels)) {
      try {
        const text = await fetchText(dataURL(`graalvm/${id}.yaml`), true);
        lentLevels = call('load-graalvm', id, text).split(',');
      } catch (error) {
        // Not kept or not measured: that level is offered only for the
        // data sets that measured it.
      }
    }
  } catch (error) {
    showError(error);
    return;
  }
  fillSelects();
  defaults();
  restore();
  readHash();
  syncControls();
  writeHash(false);
  wire();
  await render();
}

start();
