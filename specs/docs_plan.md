# Tasks: documenting the library

The design is `specs/docs.md`; section numbers and D-numbers below refer to it.
Its phase 1 (the system and a sample) is done. This plan is the part of phase 3
(section 9) that documents what a program can name: every function, type,
constant, option struct and field of `lib/`, every package, and the builtin
value types of `docs/types/`. Topics (`docs/topics/`) are not part of it.

## Where it starts and where it ends

Already documented, and left as they are: the package `str`, `str.to_upper`,
`str.replace`, `str.lines`, `str.LinesOptions` and its field; `range`;
`file.File` and `file.read_all`; `io.to_crlf`; `time.Time`; `docs/types/Str.md`;
the topic `docs/topics/errors.md`.

`go run ./internal/doc/docgen -lint -o /dev/null` exits 0 with 234 warnings,
all "has no doc comment": 173 functions, 22 packages, 15 fields, 12 constants,
7 types and 5 structs. The catalog below gives each of them to one task, and
adds the 12 missing pages of `docs/types/`.

**Acceptance of the plan:** `go run ./internal/doc/docgen -lint -o /dev/null`
exits 0 and prints nothing (no error and no warning of any kind: every function
has an example, and `@param` for each parameter when it has two or more), and
`make test` passes, running every example in both passes.

## How to run this

- Twenty tasks in five phases. The tasks of a phase run in parallel (four at
  most, which every phase respects); a phase starts when the one before it is
  merged and green. The order matters for two reasons only: the pages of
  `docs/types/` (phase 1) must exist before a doc links to them, and the
  aggregate functions of `global` (T7) explain their accumulator forms by
  linking to the `accum` docs (T4).
- Each task owns the doc comments of the entities it lists and nothing else.
  Several tasks edit the same spec (`global.stubgen`: T4, T5, T6, T7, T10,
  T11; `str.stubgen`: T8, T9; `filepath.stubgen`: T14, T15), each above
  declarations of its own. A conflict there is two comment blocks inserted at
  one place: keep both, in the order of the declarations, with a blank line
  before each.
- Prompt for a junior: the section "Rules for every task" verbatim, then the
  task verbatim, then the tech lead notes of earlier tasks that it needs. The
  junior needs nothing else from `specs/docs.md` than what the rules point it
  to.
- Review of a task: read the diff as a reader of the documentation would, and
  check a sample of claims against the implementation (`lib/<pkg>/*.go`). An
  example must show what its prose says, not only compile; a summary follows
  D9; a junior that reports a suspected bug has documented around it (rule 2).
  Collect the suspected bugs under "Findings" at the end of this file.
- After merging each task: `go test ./internal/doc ./lib/...`. At the end of
  each phase: `make test` (both passes), and `go run ./internal/doc/docgen
  -lint -o /dev/null 2>&1 | wc -l`, recorded in "Status and handoff".
- **Tech lead notes.** A bullet that starts with "Tech lead:" under a task is a
  decision taken while running the plan. It is part of the task's
  specification, and wins over the text above it.

## Rules for every task

1. **Scope.** Edit only `//` doc comments in the `.stubgen` files of the task,
   above the declarations that the task lists, and the files of `docs/types/`
   that it lists. Do not change Go code, generated files (`*.stubgen.go`),
   tests, declarations (their text or their order: reordering overloads
   renumbers their implementations), or the docs that are already there.
2. **Truth.** Before documenting a function, read its implementation in
   `lib/<pkg>/` (the overload `name0`, `name1`, ... in the order of the spec)
   and its tests (`lib/<pkg>/*_test.go`). Every claim of the doc is checked, by
   the code or by an example. When the behavior looks like a bug (it crashes,
   contradicts its own name, or differs between overloads for no reason), do
   not fix it and do not document it: leave that detail out of the doc and
   report it, with a short program that shows it.
3. **Form.** The rules are `specs/docs.md` section 4 (doc comments: 4.1 to
   4.4), section 5 (doc files, for `docs/types/`) and section 6 (the Markdown
   subset). Imitate the documented entities: `str.replace` (overloads, notes,
   `@param`), `file.read_all` (`@error`, several examples), `range` (a note per
   overload), `io.to_crlf` (`@default`), `str.lines` and `str.LinesOptions`
   (an option struct and its field), `file.File` and `time.Time` (types), and
   `docs/types/Str.md` (a type page).
4. **Summary.** The first paragraph is one sentence that ends in a period, at
   most 100 characters, starts with a verb and does not name the entity (D9):
   - a function: "Returns ...", "Reports whether ..." for one that returns a
     `Bool`, or what it does ("Writes ...", "Creates ...");
   - a type: "Holds ..." or "Represents ..."; an option struct: "Holds the
     options of [pkg.func]."; a field: what it sets ("Limits ...", "Sets
     ...");
   - a constant: "Is ..." or "Stands for ...";
   - a package: what it is for ("Works with ...", "Encodes and decodes ...").
5. **Body.** Say what a reader cannot guess from the signature: what each form
   does, what it returns (the shape of a `Map` or `List` it returns, D8), the
   edge cases (nil, empty, zero, negative, out of range), whether it closes the
   iterator or reader it is given, and the catchable errors. A builtin raises a
   catchable error only where `specs/errors.md` section 6.8 says so: give each
   of those an `@error` tag. A consumer of a reader it was given (`read`,
   `json.decode`, ...) raises whatever that reader raises: say so in one
   sentence, with no tag. Faults (a mistake of the caller) get no tag; mention
   one in the prose only when a reader would not expect it.
6. **Tags.** At the end of the doc comment, one per line, starting right after
   the `// ` (section 4.3):
   - `@param` for every parameter when the function has two or more distinct
     parameter names over its overloads, and for a lone one whose type does
     not say enough (`Any`, `Map`, `Callable`);
   - `@return` when the return type does not say what comes back (`Any`,
     `Map`, `List`, `...Any`, several values);
   - `@error` as rule 5 says; `@default` only where `docgen` asks for it;
   - `@see` for the closest siblings (`str.trim_left` for `str.trim`), and
     `@keywords` for the words a reader would search with and not find in the
     name (`length` and `size` for `len`).
7. **Overloads.** The function doc is on the first overload (section 4.2).
   Give a later overload a note, with its own example, when it does something
   that the function doc does not already say; an overload that only takes the
   same input in another form (a `Reader` for a `Str`) needs no note when the
   function doc says so.
8. **Examples.** At least one per function. Each is a whole program that
   imports what it uses, short (about 15 lines at most), and shows one
   behavior worth seeing, not every case of a test. It has an `output` block
   unless its output depends on the machine:
   - time, randomness, the environment, the working directory, the user's
     home, the time zone: print something stable derived from it
     (`print(len(shuffle([1, 2, 3])))`), or leave the `output` block out (the
     example is then only compiled);
   - standard input is not given to examples, and only standard output is
     compared: an example that reads standard input, or writes to standard
     error (`log`, `io.err`), has no `output` block, or its `output` block
     holds only what it prints to standard output;
   - files: create everything under `filepath.mkdir_temp()`, remove it with
     `filepath.remove_all(dir)` at the end (as the examples of
     `file.read_all` do), and never print a path that contains the temporary
     directory;
   - external commands: only `echo`, `printf`, `cat` and `sh -c`. The
     examples run on Unix; write prose that holds on Windows too.
   Run the example before you write its `output` block; copy the output, do
   not predict it.
9. **Links.** `[pkg.name]` links any entity of any package, documented or
   not; a builtin is `[name]` (`[print]`); a field is `[pkg.Struct.field]`.
   A builtin value type has a page to link to only from phase 2 on (in phase
   1, only `[Str]`); in prose, a type is written as code (`` `List` ``), and
   a page is linked at most once in a doc, where the reader would want to
   follow it. The only topic is `topic:errors` (with its headings, such as
   `topic:errors#library-errors`): link it, and nothing else, as a topic.
   A bracket that is not a link is escaped (`\[`) or inside backticks: a list
   literal in prose is `` `[1, 2]` ``.
10. **Layout.** A blank line before each doc comment, none added anywhere
    else. A declaration that only refers to another package's type
    (`type Duration "…/lib/time".Duration`, `type Accum *"…/lib/accum".Accum`)
    takes no doc comment: that is an error, the type is documented where it
    is declared.
11. **Verify**, from the root of the worktree:
    - `go run ./internal/doc/docgen -lint -o /dev/null 2>&1`: exit status 0,
      and no line names an entity of the task (the entities of other tasks
      still warn).
    - `go test ./internal/doc` and `go test -tags bag3ldebug ./internal/doc`
      pass (`TestDocExamples` runs every example; one subtest per example,
      named `<id>/<N>`).
    - `go generate ./lib/<pkg>/` for each spec you edited, then `git status
      --short`: only the files of the task are changed, no `.stubgen.go`.
12. **Report** the entities documented and the number of examples, each
    suspected bug (rule 2) with the program that shows it, and any claim you
    could not check. Commit with the `git-commit` skill.

## Tasks

The entities are named by id (section 7.1). For a function, the junior
documents every overload in the spec, as rule 7 says.

### Phase 1: the builtin value types, and accumulators

The type pages come first because every later doc may link to them.

- [x] **T1 Types: scalars.** `docs/types/Int.md`, `Float.md`, `Bool.md`,
  `nil.md`.
  - Front matter as section 5.2 for a type: `name`, `summary`, `keywords`,
    `related`; the body starts at level 2 (`##`). Model: `docs/types/Str.md`.
  - Cover, each with examples: literals (`Int`: decimal, hex, character
    literals such as `'a'`; `Float`: the forms of `internal/parser/lexer.lox`),
    what `type` returns, arithmetic and how `Int` and `Float` mix (division,
    overflow, `mod`), comparison and equality across types, truthiness (only
    `nil` and `false` are false), conversions (`[int]`, `[float]`, `str.into`,
    f-strings), and for `nil`: where it comes from (a missing map key, `?`
    indexing, a function with no return), what an operation on it does, and
    `??` if the language has it.
  - Learn the language from `tests/` (one `*_test.go` per feature) and
    `specs/vm.md`; claim nothing that an example or a test does not show.
- [x] **T2 Types: containers.** `docs/types/List.md`, `Map.md`, `Regex.md`,
  `Any.md`.
  - `List`: literals, indexing and slicing (as `Str.md` does for strings),
    mutation, `+` if it applies, equality, iteration, and the packages and
    builtins that work on lists (`[list]`, `[sort]`, `[len]`, ...).
  - `Map`: literals, keys (which values may be keys), `m.key` and `m["key"]`,
    a missing key, deletion (`[maps.delete]`), iteration order, equality.
  - `Regex`: the literal `` r`...` `` and `[regex]`, the syntax (Go's RE2: say
    so and link its syntax page with a URL), and the functions that take one
    (`str.match`, `str.replace`, `str.split`).
  - `Any`: what a signature means by it (any value; `Any?` also nil), and the
    list of the builtin value types, each linked.
  - Learn the language from `tests/` and `specs/vm.md`, as T1 says.
- [x] **T3 Types: streams and callables.** `docs/types/Iter.md`, `Reader.md`,
  `Writer.md`, `Callable.md`.
  - `Iter`: what a parameter of type `Iter` accepts (an iterator, and which
    values are turned into one: lists, maps, strings, readers, ...: read how
    the generated code converts an argument), `for` loops, iterator functions
    and `yield` if the language has them, pipelines (`|`), how an iterator is
    closed and why (`[close]`, `[dont_close]`), and that most builtins of
    `global` produce or consume one.
  - `Reader` and `Writer`: which values are readers (strings, files, buffers,
    processes, `[stream]`), which are writers, calling a writer with a reader
    (as `file.File` describes), and the builtins that read and write.
  - `Callable`: functions, closures, lambdas (`func(x) { ... }`), builtins,
    and the values that are callable (writers, processes, ...).
  - Sources: `tests/` (iterators, pipelines, coroutines), `specs/vm.md`
    (iterators), `lib/core` (the reader and writer interfaces),
    `internal/stub/README.md` (what each spec type accepts).
- [x] **T4 Accumulators.** `lib/accum/accum.stubgen`: the package `accum`,
  `accum.Accum`, `accum.new`, `accum.setup`, `accum.add`, `accum.result`,
  `accum.pick`. `lib/global/global.stubgen`: `global.collect`,
  `global.hist`, `global.mapreduce`.
  - There is no topic on accumulators: the doc of the package `accum` is
    where the idea is explained (what an accumulator is, how the
    accumulator forms of `avg`, `count`, `sum`, `min`, `max`, `hist` and
    `collect` make one, how `mapreduce` uses them), and every accumulator
    form of the library links to `[accum]`. Its user's view is in
    `specs/accum.md`; read that first.
  - `mapreduce` is the largest of them (`lib/global/mapreduce.go`): say what
    `key`, `value` and `reducers` may be, with an example of each form.
  - In this phase only `[Str]` has a type page (rule 9).

### Phase 2: iterators, aggregates and searching strings

- [x] **T5 Global: iterators.** `lib/global/global.stubgen`:
  `global.Iterator`, `global.map`, `global.filter`, `global.reduce`,
  `global.do`, `global.enumerate`, `global.batch`, `global.flatten`,
  `global.iterate`, `global.first`, `global.next`, `global.close`,
  `global.dont_close`.
  - `global.Iterator` is the type of `next`'s parameter: say how it differs
    from `Iter` (which accepts more than an iterator) and link `[Iter]`.
  - Say, for each function that takes an iterator, whether it closes it when
    it stops early or ends; `dont_close` and `close` are about exactly that.
  - `first` returns `...Any`: say what comes back for an empty iterator, and
    for an iterator that yields several values at a time.
- [x] **T6 Global: slicing iterators and readers.**
  `lib/global/global.stubgen`: `global.skip`, `global.skip_until`,
  `global.skip_while`, `global.take`, `global.take_until`,
  `global.take_while`, `global.stream`, `global.read`, `global.discard`,
  `global.print_iter`, `global.probe`, `global.probe_iter`.
  - `skip` and `take` have a `Reader` overload, which counts bytes: give it a
    note.
  - `take_while`'s `inclusive`; `read`'s `n` (the default `-1`); what `stream`
    makes of the values an iterator yields.
  - `probe` and `probe_iter` write where? Read the code: an example's
    `output` block holds only standard output (rule 8).
- [x] **T7 Global: aggregates.** `lib/global/global.stubgen`: `global.avg`,
  `global.count`, `global.sum`, `global.min`, `global.max`, `global.unique`.
  Depends on T4.
  - Each of the first five has an accumulator form (`f(acc Accum) Accum`).
    Follow the pattern that T4 set (its tech lead note says what it is): a
    note on that overload that links `[accum]`, with an example.
  - Tech lead: a note on the accumulator overload is not possible: it is
    declared first, so a doc comment on it would be the function doc (4.2),
    and the order may not change (rule 1). T4 set this pattern instead, and
    `global.hist` is its model:
    - The accumulator overload has no doc comment. The function doc is on the
      next overload, the iterator form, and is about the main form first:
      summary, body, example.
    - After that, one paragraph that starts "With an accumulator, `f(acc)` is
      the accumulator form of the function." It says that it sets up `acc`
      and returns it, which makes `f` a reducer for `[reduce]` and
      `[mapreduce]`, and that the idea is explained in `[accum]` (linked
      once). It then says what the accumulator's result is when that differs
      from the main form (nothing added, `nil` skipped, a new value each
      time).
    - A short example of its own right after the paragraph, usually
      `print(mapreduce(rows, .key, .field, f))`, with an `output` block.
    - Tags on the function doc: `@param acc the accumulator to set up.`, and
      `@param` for every other parameter. No `@return`: on the function doc it
      would apply to the accumulator form too, so the main form's result is
      said in the prose. A sentence about `nil` in the main form goes in the
      main body, not in the accumulator paragraph.
  - The iterator form and the variadic form (`max(v, rest...)`): what an
    empty input gives, how `Int` and `Float` mix, what is compared and how
    (`min` and `max` of strings?).
  - `unique`'s `key`.
- [x] **T8 Str: searching and splitting.** `lib/str/str.stubgen`:
  `str.find`, `str.find_last`, `str.match`, `str.match_all`, `str.contains`,
  `str.contains_any`, `str.count`, `str.has_prefix`, `str.has_suffix`,
  `str.equal_fold`, `str.cut`, `str.split`.
  - The functions that return `Any` (`find`, `match`, `match_all`, `split`):
    `@return` saying what comes back, and nil when nothing matches.
  - `match` and `match_all`: the shape of a match (the groups).
  - `split`: both overloads and `n` (its `-1` default is derived).
  - `cut` returns three values: show them.

### Phase 3: strings, values, the program, files

- [x] **T9 Str: transforming and converting.** `lib/str/str.stubgen`:
  `str.trim`, `str.trim_left`, `str.trim_right`, `str.trim_space`,
  `str.trim_prefix`, `str.trim_suffix`, `str.to_lower`, `str.to_title`,
  `str.fields`, `str.repeat`, `str.into`, `str.join`.
  - `trim` and its kin take a cutset, not a prefix: show the difference with
    `trim_prefix`. The parameter of `trim_suffix` is named `prefix` in the
    spec: document it under that name (`@param prefix`), as the
    declaration may not change.
  - `str.into`: how each type of value is turned into text (the same as
    `print`?).
  - `str.join`: what the iterator may yield (only strings?).
- [x] **T10 Global: values.** `lib/global/global.stubgen`:
  `global.len`, `global.has`, `global.in`, `global.type`,
  `global.deep_equal`, `global.mod`, `global.regex`, `global.sha1`,
  `global.shuffle`, `global.sort`.
  - `sort` is declared loosely (`sort(v Any?, args ...Any) List`; see its
    `REVISIT` comment in `lib/global/sort.go`). The body has to say what the
    signature cannot: what `v` may be, what `args` may hold, the order, and
    whether the sort is stable. An example per form.
  - `type`: the names it returns, which the `@typename` of the types and the
    pages of `docs/types/` already give for some (`"str"`, `"time"`,
    `File`): a table of them.
  - `mod`: the sign of the result with negative operands, and `Float`.
  - `has` and `in`: what "contains" means for each kind of container.
  - `shuffle`: an example whose output does not depend on chance (rule 8).
- [x] **T11 Global: the program and its output.**
  `lib/global/global.stubgen`: the package `global`, `global.print`,
  `global.log`, `global.print_table`, `global.PrintTableOptions` and its
  fields (`alignright`, `minwidth`, `padding`, `padchar`), `global.prompt`,
  `global.args`, `global.narg`, `global.env`, `global.sleep`.
  - The package doc: the builtins, which need no import. Its summary starts
    with a verb like every other one.
  - `print`: how it shows each kind of value (lists, maps, nil, strings
    inside a list), and the separator between arguments. `log`: where it
    writes.
  - `print_table`: what the iterator yields (rows as lists? maps?), and each
    option, with an example of the struct as a `Map` argument (as
    `str.lines` does with `{max_line_size: 6}`).
  - `prompt`: both forms, and the keys of its `Map`; reads the terminal, so
    its examples have no `output` block. Its `@error error.IO` (6.8).
  - `args`, `narg`: what they return, and how they relate to the program
    parameters of `!param` (`internal/meta`, `cmd/bag3l/flags.go`). `env`
    with and without a name.
- [x] **T12 File.** `lib/file/file.stubgen`: the package `file`,
  `file.OpenOptions` and its fields (`read`, `write`, `append`, `create`,
  `excl`, `trunc`), `file.create`, `file.open`, `file.stat`, `file.seek`,
  `file.write_to`, `file.create_temp`, `file.remove`, `file.name`.
  - `open` without options, and what each combination of options means (they
    map onto Go's `os.OpenFile` flags: say so in Bag3l terms).
  - `stat` returns a `Map`: the keys and what they hold (D8), for both
    overloads.
  - `seek`'s `whence` values; `remove`'s result; `create_temp`'s pattern.
  - `@error` for each, as 6.8 lists them (`error.NotFound` and `error.IO`).

### Phase 4: streams, paths, time

- [x] **T13 I/O and buffers.** `lib/io/io.stubgen`: the package `io`,
  `io.in`, `io.out`, `io.err`, `io.from_crlf`. `lib/buf/buf.stubgen`: the
  package `buf`, `buf.Buffer`, `buf.new`, `buf.len`, `buf.cap`, `buf.read`,
  `buf.read_byte`, `buf.read_rune`, `buf.unread_byte`, `buf.read_from`.
  - `io.out` and `io.err`: what the optional reader does, and what the writer
    they return is for. `io.in` reads standard input: no `output` block.
  - `io.from_crlf`: its three overloads, and its `@see io.to_crlf`.
  - `buf.Buffer`: a reader and a writer? What calling it does. `read_byte`
    and `read_rune` at the end of the buffer (`Any`: nil?); `buf.read` versus
    the builtin `[read]`.
- [x] **T14 Paths.** `lib/path/filepath/filepath.stubgen`: the package
  `path/filepath`, `path/filepath.abs`, `base`, `clean`, `dir`, `ext`,
  `from_slash`, `to_slash`, `is_abs`, `join`, `match`, `rel`, `split_list`,
  `volume_name` (all `path/filepath.`).
  - These wrap Go's `path/filepath`: say what each does on paths, with the
    separator of the system; the examples use `/` (rule 8).
  - `match`: the pattern syntax, and that a bad pattern is a fault (6.8).
    `rel` of unrelated paths is a fault. `abs`: `@error error.IO`, and its
    result depends on the working directory (rule 8).
  - Tech lead: merged, except `path/filepath.match`, which is left
    undocumented. Its arguments are swapped in the Go code (F28), so every
    example would document the bug, and this plan fixes none. The task stays
    open until that is decided: fix `match0` and document it (its syntax is
    doublestar's, `**` and `{a,b}` included, not Go's `filepath.Match`), or
    document it as it is.
  - Tech lead: decided by the user: `match0` is fixed (it takes the pattern
    first, as the spec declares, with a test in
    `lib/path/filepath/filepath_test.go`), and `match` is documented.
- [x] **T15 The file system and the process.**
  `lib/path/filepath/filepath.stubgen`: `path/filepath.exists`, `is_dir`,
  `ls`, `mkdir`, `mkdir_all`, `mkdir_temp`, `remove`, `remove_all`,
  `rename`, `eval_symlinks`. `lib/os/os.stubgen`: the package `os`,
  `os.home_dir`, `os.get_workdir`, `os.set_workdir`.
  `lib/runtime/runtime.stubgen`: the package `runtime`,
  `runtime.script_dir`.
  - `@error` for each, as 6.8 lists them. `exists` and `is_dir` of a path
    that does not exist: false, or an error?
  - `ls`: what the iterator yields (names? maps?), and in what order.
  - `remove` returns a `Bool`: when is it false?
  - The results of `os` and `runtime` depend on the machine (rule 8).
    `set_workdir` changes the working directory of the whole process: its
    example restores it.
- [x] **T16 Time.** `lib/time/time.stubgen`: the package `time`,
  `time.Duration`, `time.Location`, the constants `time.NANOSECOND`,
  `MICROSECOND`, `MILLISECOND`, `SECOND`, `MINUTE`, `HOUR`, and
  `time.now`, `from_unix`, `parse`, `format`, `unix`, `unix_nano`,
  `to_map`, `utc`, `local`, `in`, `fixed_zone`, `load_location`,
  `truncate`.
  - `Duration`: how one is made (a constant times an `Int`), printed
    (`1m30s`), and combined; `@typename` if `type` gives it a name of its
    own. `Location`: likewise.
  - `format` and `parse`: the layout is Go's reference time; most readers do
    not know it. Explain it with a table of the common elements, and link
    Go's documentation with a URL. The default layout is RFC 3339.
  - `to_map`: its keys (D8). `parse`: `@error error.Parse`.
  - Examples: build times with `from_unix`, `parse` and `fixed_zone`, never
    print `now` or `local` (rule 8). `load_location` with `"UTC"`. An
    unknown zone name is a fault (6.8).

### Phase 5: processes, encodings, errors, collections

- [x] **T17 Processes and coroutines.** `lib/exec/exec.stubgen`: the
  package `exec`, `exec.Process`, `exec.exec`, `exec.with_dir`,
  `exec.with_env`, `exec.with_partial_env`, `exec.with_stderr`,
  `exec.with_combined_output`, `exec.read_all`. `lib/co/co.stubgen`: the
  package `co`, `co.start`, `co.run_with_timeout`.
  - `Process`: when the command starts, what reading it gives, what calling
    it does, and the exec literal that makes one (find its syntax in
    `tests/` and `internal/parser`). `@error error.Exec` and
    `error.Timeout` as 6.8 says, and that `read_all` returns a non-zero
    exit status instead of raising.
  - `with_env` versus `with_partial_env`: what each does to the environment
    the command inherits.
  - `co.start`: what a coroutine is here (`specs/vm.md`, coroutines; the
    tests of `lib/co` and `tests/`), and what `run_with_timeout` cancels
    (6.8: `sleep` and the reads of a `Process`; `@error error.Timeout`).
  - Commands in examples: rule 8.
- [x] **T18 Encodings.** The packages `encoding/base64`, `encoding/csv`,
  `encoding/hex` and `encoding/json`, in their specs under `lib/encoding/`:
  `encoding/base64.Options` and its fields (`strict`, `mode`),
  `encoding/base64.encode`, `decode`; `encoding/csv.DecodeOptions` and its
  field `columns`, `encoding/csv.decode`, `encode`;
  `encoding/hex.encode`; `encoding/json.EncodeOptions` and its fields
  (`indent`, `prefix`), `encoding/json.encode`, `decode`, `pretty`.
  - The values of `mode`, and what `strict` changes.
  - `csv.decode`: what each record is, with and without `columns`.
    `csv.encode`: what the iterator yields, and where it writes without
    `out`.
  - `json`: how each Bag3l value maps to JSON and back (a table), and the
    order of keys. A value that cannot be encoded is a fault (6.8).
  - `@error error.Parse` where 6.8 lists it.
- [x] **T19 Errors and lists.** `lib/error/error.stubgen`: the package
  `error`, `error.ErrorType`, the constants `error.Error`, `IO`,
  `NotFound`, `Parse`, `Exec`, `Timeout`, and `error.new`, `error.is`.
  `lib/list/list.stubgen`: the package `list`, `list.append`,
  `list.append_iter`, `list.find`, `list.into`.
  - The `error` package links `topic:errors` for the language side (`try`,
    `catch`, `throw`): read that topic and `specs/errors.md` section 1, and
    do not repeat them. Each constant says what raises it (6.8) and its
    parent (`lib/core/errors.go`: `NotFound` descends from `IO`); a `catch`
    example for one of them at least.
  - `error.new`'s `parent` (default nil: the root, `error.Error`?).
  - `list.append`: does it change `l`, or return a new list? `list.find`:
    what it returns when `v` is absent.
- [x] **T20 Maps and conversions.** `lib/maps/maps.stubgen`: the package
  `maps`, `maps.clone`, `maps.update`, `maps.union`, `maps.delete`,
  `maps.make`. The packages `bool`, `int`, `float` and `math` (each spec
  under `lib/<pkg>/`): `bool.into`, `int.parse`, `int.into`, `float.parse`,
  `math.trunc`.
  - `update` and `union`: both forms; which side wins on a shared key; what
    the `Callable` receives and returns; whether `m` changes. `maps.make`:
    what the iterator yields, and `f`.
  - `int.parse`'s `base` (0: from the prefix, as Go's `strconv.ParseInt`?).
    `int.into` of each type (a `Float` is truncated?). `bool.into`: the
    truthiness of each value. `@error error.Parse` where 6.8 lists it.
  - `math.trunc` returns a `Float` for both overloads.

## Findings

Suspected bugs that juniors reported (rule 2), for the tech lead to collect.
None is fixed by this plan, but for F28. Each is filed as a GitHub issue.

- F1 (T1, T2, T3; #91) The names that `type` returns differ in case and form:
  `print(type(1), type(1.5), type(true), type("a"), type([]), type({}))`
  prints `Int float Bool str list map`; `type(print)` is `Func`,
  `` type(r`a`) `` is `Regex`, a native iterator (`range(1)`) is `Iterator`
  and a generator `iterator`, a `stream` is `reader` and `io.in()` is
  `Reader`, a `buf.new()` is `Writer` although it is a reader too. The type
  pages give a name only where it looks deliberate (`str`, `list`, `map`,
  `nil`).
- F2 (T1; #92) An integer literal out of the range of an `Int` clamps without an
  error: `print(9223372036854775808)` prints `9223372036854775807`, and
  `-9223372036854775808` gives `-9223372036854775807`. The parser ignores the
  error of `strconv.ParseInt` (`internal/parser/parser.go`, the NUMBER case).
- F3 (T1; #93) `print(mod(7.5, 2))` fails with "operation not supported", though
  `/` takes `Float`s. Maybe intended; T10 documents `mod`.
- F4 (T1; #94) `bool.into(nil)`, `int.into(nil)` and `str.into(nil)` are faults
  ("invalid argument at index 0"): their parameter is `Any`, not `Any?`, odd
  for the truthiness of `bool.into`.
- F5 (T1; #95) A format of the wrong kind in an f-string writes Go's error text:
  `print(f"{2%.1f}")` prints `%!f(int64=2)`.
- F6 (T2; #96) A slice of a list shares the storage of the list:
  `var a = [1, 2, 3, 4]; var s = a[0:2]; s[0] = 99; print(a)` prints
  `[99 2 3 4]`, and `list.append(s, 99)` then overwrites `a[2]`
  (`internal/vm/list.go`, `Slice`).
- F7 (T2; #97) `1 == 1.0` is true, but a map key and the searches of a list tell
  them apart: `var m = {}; m[1] = 1; print(m[1.0]?)` prints `<nil>`, and
  `list.find([1, 2.0], 2)` gives nil.
- F8 (T2; #98) An invalid regex literal panics the VM after reporting the error:
  ``print(r`(`)`` prints the compile error, then "panic: assert: operand stack
  underflow at ip 2 (opcode Call)".
- F9 (T3; #99) `return` inside a `for` loop does not close the loop's iterator
  (`break` does): with a generator `g` that defers `print("closed")`,
  `func f() { for x in g() { return x } }; print(f())` never prints
  "closed". `specs/vm.md` promises only the end, `break` and an error.
- F10 (T3; #100) Calling a writer with a reader closes the reader for a `Buffer`
  (`core.WriterBase.Call` calls `CloseReader`) but not for a `File`
  (`lib/file/file.go`, `File.Call`).
- F11 (T3; #101) Calling an iterator after its end: a generator returns `false`, a
  native iterator faults (`var it = range(2); it(); it(); it()`: "external
  function was expected to return at least 1 values").
- F12 (T4; #102) A path string with a comma is accepted and its tail dropped:
  `core.ParsePathExpr` returns the text after the comma as `extra`, which
  `mapreduce` and `accum.pick` ignore, so `mapreduce(rows, ".a,.b", count)`
  groups by `.a` only (from the code; not run).
- F13 (T7; #103) `unique` does not close its iterator when it fails, though the
  other aggregates do: with a generator that defers `print("closed")`,
  `unique(gen(), .x)` faults on the `Int`s and never prints "closed".
- F14 (T6; #104) `stream` panics with a Go nil dereference when the iterator gives
  nil: `print(read(stream([nil])))` (`lib/global/stream.go:43`,
  `v[0].String()`).
- F15 (T6; #105) `read(r, n)` with `n > 0` on a reader at its end is a fault whose
  text is `EOF`: `var b = buf.new("abc"); read(b, 2); read(b, 2); read(b, 2)`.
  `lib/global/read_test.go` (`count_at_eof`) expects it, so it may be meant;
  `read` and `Reader.md` say only "fewer when the reader ends first".
- F16 (T5; #106) `do` does not close its iterator when the callback fails
  (`lib/global/do.go`, `do0` returns the error of `m.Call` as it is), though
  `map`, `filter` and `reduce` do.
- F17 (T5; #107) `batch` with a negative `n` panics:
  `list.into(batch([1, 2], -1))` gives "panic: runtime error: makeslice: cap
  out of range" (`lib/global/batch.go:29`). `batch(x, 0)` gives nothing.
- F18 (T5; #108) A lambda whose body calls a function that returns nothing faults
  when it runs: `range(2) | do(&x -> print(x))` fails with "external function
  was expected to return at least 1 values"; `func(x) { print(x) }` works.
  Maybe meant: a lambda returns its expression.
- F19 (T9; #109) `str.join` panics with a Go nil dereference on a nil element:
  `str.join([nil], ",")` (`lib/str/str.go:237`, `v[0].String()`).
- F20 (T9; #110) `str.to_title` maps every letter to its title case (Go's
  `strings.ToTitle`), so `str.to_title("hello world")` is `HELLO WORLD`, the
  same as `to_upper` but for a few digraphs such as `ǆ`;
  `lib/str/str_test.go:147` pins it. The name suggests capitalizing words. The
  doc says what it does.
- F21 (T10; #111) `deep_equal(1, 1.0)` and `deep_equal([1], [1.0])` are false,
  though `1 == 1.0` is true (see F7). `deep_equal(nil, nil)` is a fault
  (its parameters are `Any`); the doc says so.
- F22 (T10; #112) `sort` by a path does not keep the values that have no key in any
  order among themselves, since its `Less` is true both ways for them:
  `sort([{name: "ann"}, {name: "bob"}, {name: "cid"}], ".address.city")`
  gives bob, cid, ann.
- F23 (T10; #113) `sort(v, x)` with an `x` that is neither a string nor a callable
  ignores it: `sort([2, 1], 1)` sorts as `sort([2, 1])`. A callable after a
  path string is accepted by `core.ParsePathExpr` (from the code; not run).
- F24 (T11; #84) `print_table` panics when a row is a list: `print_table([[1, 2]])`
  reaches `panic("not impl")` (`lib/global/print_table.go:112`).
- F25 (T11; #114) `prompt` with `validate` on a `"select"` or `"multi-select"`
  question panics once answered: "interface conversion: interface {} is
  core.OptionAnswer, not string" (`lib/global/prompt.go`,
  `surveyValidator.Validate`); run in a pty.
- F26 (T11; #115) `prompt`: `default` does nothing for `"multi-select"` (it passes a
  string, where survey reads `[]string` or `[]int`), and `filtermessage` is
  accepted and does nothing (survey overwrites it). From the source; not run.
  The doc leaves `filtermessage` out.
- F27 (T12; #116) `file.create_temp` does not call `m.RegisterCloser`, unlike
  `file.open` and `file.create` (`lib/file/file.go`), so its file may stay
  open when the VM ends. From the code; not run.
- F28 (T14) `path/filepath.match` uses its arguments the wrong way round:
  the spec declares `match(pattern Str, path Str)` and the generated code
  passes them in that order, but `match0(m, path, pattern string)`
  (`lib/path/filepath/filepath.go:62`) names them the other way, so
  `filepath.match("*.txt", "a.txt")` is false and
  `filepath.match("a.txt", "*.txt")` is true. No test covers it. Its pattern
  syntax is that of `doublestar.PathMatch` (`**`, `{a,b}`), not Go's
  `filepath.Match`. Fixed after phase 5: `match0` takes the pattern first,
  and `match` is documented.
- F29 (T16; #117) A zero duration is never `==` the `Int` 0, though `<`, `<=`, `>`
  and `>=` take 0: `var z = 0 * time.SECOND; print(z == 0, z <= 0, z >= 0)`
  prints `false true true`.
- F30 (T15; #118) `filepath.ls` of a directory written without a trailing
  separator gives the directory itself, not what it holds: `ls("q")` gives
  `q true`, and `ls("q/")` lists it; `ls("missing")` gives nothing, and
  `ls("missing/")` raises `error.NotFound` (`specs/errors_tasks.md` notes
  it). The doc says to end the path with a separator or to use `dir/*`.
- F31 (T15; #119) `filepath.is_dir` uses `Lstat`, so a symbolic link to a directory
  is not a directory, though `file.stat` follows links. The doc says nothing
  of links for `is_dir`.
- F32 (T13; #120) `read(io.in())` closes the standard input when it reads it to the
  end, so a second read raises `error.IO` ("file already closed"). It follows
  from `read` closing what it reads to the end, and the doc of `io.in` says
  so; listed in case it is not meant.
- F33 (T20; #121) `maps.make` does not close its iterator when it fails
  (`lib/maps/maps.go`, `make0`): with a generator that defers
  `print("closed")`, `maps.make(gen(), func(x) { return x })` faults and never
  prints "closed".
- F34 (T18; #122) `csv.encode` panics with a Go nil dereference on a nil field:
  `[["a", nil]] | csv.encode` (`lib/encoding/csv/csv.go:134`).
- F35 (T18; #123) The options of `base64` without `mode` are a fault ("invalid
  mode"): `base64.decode("aGVsbG8=", {strict: true})`. The default `"std"`
  applies only when no options are given (`newEncoding`, `opts == nil`).
- F36 (T18; #86) `json.encode` of a map with a key that is not a string writes
  invalid JSON: `var m = {}; m[1] = "x"; print(json.encode(m))` prints
  `{1:"x"}`, which `json.decode` rejects. The doc says the keys should be
  strings.
- F37 (T18; #124) `json.encode` ignores `prefix` when `indent` is empty
  (`json.encode([1, 2], {prefix: ">"})` gives `[1,2]`), and `json.decode` of a
  `Str` ignores what follows the first value (`json.decode("[1] garbage")`
  gives `[1]`).
- F38 (T17; #125) A `var` statement whose line ends with an exec literal does not
  parse: ``var p = e`echo hi` `` and, on the next line, `print(read(p))` fail
  with "unexpected ID" on the second line; a `;` or parentheses work.
- F39 (T17; #126) A coroutine started inside `co.run_with_timeout` shares its
  deadline, so when `run_with_timeout` returns, a child still in `sleep` dies
  with the fault "context canceled" and the program exits 1:
  `co.run_with_timeout(func() { co.start(func() { sleep(time.SECOND) }) },
  20 * time.MILLISECOND)`.
- F40 (T17; #127) `exec.with_env` and `exec.with_partial_env` each set the whole
  environment, so a second call replaces the first:
  `exec.with_partial_env(exec.with_partial_env(p, "NAME=bob"), "X=1")` loses
  `NAME`. In an exec literal, `~` expands anywhere outside quotes (`a~b`).
- F41 (T19; #128) `list.find(l, nil)` is a fault (its `v` is `Any`), so a program
  cannot look for nil in a list; `list.into(nil)` and
  `list.append_iter(l, nil)` are faults too (`Iter`, not `Iter?`). Maybe
  meant.
- Not a bug: `filepath.rel(targ_path, base_path)` takes the target first, the
  reverse of Go's `filepath.Rel(base, targ)`; it is documented as it is.
- Not a bug: the order of `unique` is that of a Go map and changes from run to
  run; its doc says the order is unspecified. `discard(nil)` is a fault, since
  `discard` takes `Any`, where the `Iter?` functions take nil as empty.
- Not a bug of the library: `docs/types/Str.md` says a character literal is
  the `Int` of its byte, which holds for ASCII only (`'é'` is 233, its code
  point). The plan leaves that page as it is (#129).

## Status and handoff

The tech lead keeps this section: what each merged task decided that later
tasks need (T4's pattern for the accumulator forms, above all), and the count
of `docgen -lint` warnings at the end of each phase.

**`make test` in this environment.** Three packages fail in both passes at
the base commit of the plan (`72a3e7f`) as on every later one:
`internal/debugger/client`, `internal/debugger/dapserver` and
`internal/debugger/tui`. Their tests put Unix sockets and paths under the
temporary directory, and macOS's (`/var/folders/.../T/`) makes the socket
paths longer than the 103 bytes a Unix socket allows. The plan changes no Go
code; every other package passes in both passes, and that is what a phase
checks (#130).

**Phase 1** (T1 to T4), merged. `docgen -lint`: 224 lines, all warnings (the
10 entities of T4 left the 234).

- T1, T2, T3: every page of `docs/types/` exists (`Str`, `Int`, `Float`,
  `Bool`, `nil`, `List`, `Map`, `Regex`, `Any`, `Iter`, `Reader`, `Writer`,
  `Callable`), so from phase 2 on a doc links a type page as rule 9 says.
  `Any.md` links all of them (a tech lead commit, once they existed).
- What the pages established, which a later doc must agree with: `??` is a
  ternary (`cond ?? a : b`, by truthiness), not a nil default; `or` gives a
  default. Reading a missing map key is a fault, and `m.key?` gives nil. A
  function that returns nothing gives no value: using it is a fault. There
  are no hex or exponent literals; `int.parse` and `float.parse` read them.
  Dividing by zero, `Int` or `Float`, is a fault. An `Iter` parameter takes an
  iterator, a `List` or a `Map` (a pair at a time), and nil where it says
  `Iter?`; a `Str` and a reader are faults. A `Reader` parameter takes a
  reader or a `Str`. A writer is called with a reader and returns the number
  of bytes written. `sort` and `shuffle` change their list and return it, and
  `unique` does not keep the first-seen order (T2 saw it; T7 and T10 check).
- T4: the pattern for the accumulator forms is the "Tech lead:" note of T7.
  `collect` has only the accumulator form, and its doc is a plain function
  doc. `accum.Accum` has `@typename accum`.

**Phase 2** (T5 to T8), merged. `docgen -lint`: 181 lines, all warnings (the
43 entities of the phase left the 224).

- Wording for closing, which later docs follow: a function that reads an
  iterator before it returns says "It closes iter when it returns, also when
  it fails."; one that returns an iterator says that the iterator it returns
  closes iter "when it ends, and when it is closed" (and when the callback
  fails, for `map` and `filter`).
- T5: `global.Iterator` has no `@typename` (F1). `next` returns the values and
  then a `Bool`, so a call that asks for one value gets only the `Bool`.
- T6: `probe` and `probe_iter` write to the standard error. `print_iter`,
  `probe` and `probe_iter` carry `@error error.IO` for a failed write of the
  standard output or error, as 6.8 says of `print` and `log`: T11 does the
  same for `print` and `log`. `read` and `discard` raise what their reader
  raises, in prose and with no tag.
- T7: the accumulator forms follow T4's pattern. `avg` always gives a `Float`;
  `sum`, `min` and `max` of nothing give nil; `min` and `max` compare strings
  byte by byte.
- T8: a match of `str.match` is a list of the whole match and then the text of
  each group, an empty string for a group that took no part; `str.match_all`
  gives nil, not an empty list, when nothing matches.
- Tech lead: the doc comments of phases 1 and 2 were reflowed at the end of
  the phase so that no line passes 80 columns, as the docs written before them.
  Later tasks keep their lines within 80 columns.

**Phase 3** (T9 to T12), merged. `docgen -lint`: 129 lines, all warnings (the
52 entities of the phase left the 181).

- T9: `str.into` writes what `print` writes. `str.join` takes elements of any
  type and turns each into text as `str.into` does.
- T10: `type` has a table of one name for each value type that has one
  (`"Int"`, `"float"`, `"Bool"`, `"str"`, `"list"`, `"map"`, `"nil"`,
  `"Regex"`, `"Func"`, `"time"`, `"duration"`, `"location"`, `"File"`,
  `"accum"`, `"Process"`, `"error"`, `"error_type"`); iterators, readers and
  writers have no single name (F1), and their docs give none. `sort` and
  `shuffle` change a list in place and return it, and make a new list of any
  other iterable. `sha1` gives the 20 raw bytes and does not close its reader.
  `mod` takes two `Int`s or two `time.Duration`s; `len` of a `Buffer` is the
  number of bytes it holds.
- T11: `args` and `narg` are about the call of the enclosing function (the
  plan's guess that they relate to the program's parameters was wrong: at the
  top level they give `[]` and 0). `print`, `log` and `print_table` carry
  `@error error.IO`; `sleep` carries `@error error.Timeout` and links
  `co.run_with_timeout`.
- T12: a missing file is `error.NotFound`, and `excl` on an existing one
  `error.IO`. `file.stat` gives `name`, `size`, `mod_time` (a `time.Time`) and
  `is_dir`. `file.remove` closes the file and is false when it was gone
  already.
- Tech lead: three doc comments of phases 2 and 3 followed a declaration that
  already had a blank line after it, which left two (rule 10); the extra lines
  are removed. A doc comment replaces the blank line it follows; it does not
  add one.

**Phase 4** (T13 to T16), merged but for `path/filepath.match` (F28).
`docgen -lint`: 63 lines, all warnings: `path/filepath.match` and the 62
entities of phase 5.

- T13: `buf.read` is the builtin `read`. `io.out(r)` and `io.err(r)` write
  `r`, close it, and return the writer; all three of `io` carry `@error
  error.IO`. `buf.Buffer` has no `@typename` (F1).
- T14: the package doc of `path/filepath` covers both halves (paths and the
  file system).
- T15: `exists` and `is_dir` of a missing path are false, not an error. `ls`
  gives a path and a `Bool` (is a directory) for each entry; a directory
  written with a trailing separator is listed sorted by name, and a pattern
  (doublestar: `*`, `?`, `[...]`, `{a,b}`, `**`) is walked lazily.
  `runtime.script_dir` cannot run in an example (`internal/btesting` sets no
  script directory), so its example is only compiled.
- T16: `Duration` has `@typename duration` and `Location` `@typename
  location`. A `Duration` takes `+` and `-` with a duration, `*` and `/` by an
  `Int`, `/` by a duration (an `Int`), and orders against another duration or
  against 0.

**Phase 5** (T17 to T20), merged. `docgen -lint`: exit status 0, one line:
the warning that `path/filepath.match` has no doc comment (F28, T14).

- T17: `exec.Process` has `@typename Process`. `docgen` takes `@error` on a
  function only, so what reading a process raises is prose in the doc of
  `Process`, and the tags are on `exec.read_all` and `co.run_with_timeout`.
  The doc of `exec.exec` describes the exec literals.
- T18: the tables of how values map to JSON and back are in the package doc
  of `encoding/json`. The four `encoding` packages have package docs.
- T19: `error.ErrorType` has `@typename error_type`; its doc gives the fields
  of an error type (`description`, `parent`) and of an error (`message`,
  `type`, `data`).
- T20: the packages `bool`, `int`, `float` and `math` have package docs.

**F28**, after phase 5: `match0` is fixed and `match` documented, so `docgen
-lint -o /dev/null` exits 0 and prints nothing.

**Where the plan ends.** Every entity of `lib/` and every page of
`docs/types/` is documented. `make test` passes in both passes but for `internal/debugger/dapserver` and
`internal/debugger/tui` (and, on some runs, `internal/debugger/client`),
which fail at the base commit of the plan too, for the length of the socket
paths under macOS's temporary directory (see above); the plan changes no Go
code but `match0` (F28), and `internal/doc` (every example) passes in both passes.
