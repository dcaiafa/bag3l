---
name: Reader
summary: Represents a source of bytes that is read in order, such as a file or a process.
keywords: [stream, input, read, stdin, bytes, file, process]
related: [read, stream, take, skip, str.lines, io.in, file.File, buf.Buffer, exec.Process]
---

A reader is a source of bytes that a program reads from start to end, without
holding all of it at once: a file, the output of a command, the standard input,
or a buffer. Builtins that consume text or bytes, such as [read], [str.lines]
and [encoding/json.decode], take a `Reader`, so they work the same on all of them.
[Writer] is the other direction, a destination of bytes, and [Iter] is a
sequence of values instead of bytes.

## What a `Reader` parameter accepts

A parameter of type `Reader` takes:

- a reader, which is used as it is;
- a [Str], whose bytes are the contents to read;
- a value of a type that a program created with the [trait][Type] `reader`, for
  which the trait makes a reader;
- `nil`, as an empty reader, only where the signature says `Reader?`.

Any other value is a fault. That includes a `List` and an iterator: [stream]
makes a reader of an iterator.

```b3
import "str"

print(read("hello world", 5))
print(read(nil) == "")
print(List(str.lines("a\nb\nc")))
```
```output
hello
true
[a b c]
```

## Which values are readers

| Value | Made by |
| --- | --- |
| a file | [file.open], [file.create], [file.create_temp] |
| a buffer | [buf.Buffer] |
| a process, which gives its standard output | [exec.exec], and the exec literals, such as ``e`echo hi` `` |
| the standard input | [io.in] |
| the lines of an iterator, one value to a line | [stream] |
| a reader that changes another one | [take], [skip], [io.to_crlf], [io.from_crlf] |
| a value that reads and writes another one, without its carriage returns | [io.from_crlf] of a buffer or a file, an [io.ReadWriter] |

A process starts when it is first read, and a reader that is made from another
one reads from it as it is read itself. [take] and [skip] accept a `Str` too, and
return a reader.

A file, a buffer and an [io.ReadWriter] are writers as well: see [Writer].

```b3
import "str"

e`printf "one\ntwo\n"` | str.lines | List | print
"from a pipe" | e`cat` | read | print
```
```output
[one two]
from a pipe
```

In the second line, the value on the left of the pipe is the standard input of
the command.

`stream` turns each value of an iterator into a line, the text of the value
followed by a line feed:

```b3
var r = stream(["x", "y"])
print(read(r) == "x\ny\n")

print(read(skip(take("abcdef", 4), 1)))
```
```output
true
bcd
```

## `is Reader`

`v is Reader` is true for a reader itself, the values of the table above. A
parameter takes more than that: a `Str` is not a reader, and neither is `nil`,
nor a value of a type that a program created with `reader`. So a function that
takes either a stream or text can tell which one it got.

A reader made by [io.in], [stream], [take], [io.to_crlf] or [io.from_crlf] has
the type `Reader`, except what [io.from_crlf] makes of a value that can be read
and written: it is an [io.ReadWriter]. A file, a buffer and a process have types
of their own as well: [file.File], [buf.Buffer] and [exec.Process].

```b3
import "buf"

func source(v) {
  if v is Reader {
    return f"a reader of the type {type_of(v)}"
  }
  if v is Str {
    return "text"
  }
  return "neither"
}

print(source(buf.Buffer("abc")))
print(source(stream(["abc"])))
print(source("abc"))
print(source(nil))
```
```output
a reader of the type buf.Buffer
a reader of the type Reader
text
neither
```

## Types of a program

The `reader` of a type that a program created returns a [Str] or a reader, and
a builtin that takes a `Reader` reads that. The builtin asks for a reader each
time that it is given the value, and closes the reader that it got, not the
value: so two calls of `read(v, 3)` give the same three bytes.

```b3
var Page = Type("Page", {
  reader: func(p) { return unwrap(p) },
})

var p = Page("hello, world")

print(read(p, 5))
print(read(p, 5))
print(read(p))
print(p is Reader)
```
```output
hello
hello
hello, world
false
```

## Reading

[read] returns what a reader holds as a string. `read(r)` reads all of it, and
`read(r, n)` reads at most `n` bytes, fewer when the reader ends first, and can
be called again for the next ones. The other builtins that take a reader, such
as [str.lines], [sha1], [encoding/json.decode] and [encoding/csv.decode], read it to the end, or
as far as they need.

[read] closes a reader that has something to release, such as a file, when it
reads all of it, and [close] closes one at any other time. A file that the
program passes to `read(f, 4)`, and that it has only partly read, is still
open:

```b3
import "error"
import "file"
import "path/filepath"

func is_closed(f) {
  try {
    file.stat(f)
    return false
  } catch e is error.IO {
    return true
  }
}

var dir = filepath.mkdir_temp()
var path = filepath.join(dir, "data.txt")
file.write_to("some data", path)

var f = file.open(path)
print(read(f, 4))
print(is_closed(f))
print(read(f))
print(is_closed(f))

filepath.remove_all(dir)
```
```output
some
false
 data
true
```

A builtin that reads a reader raises whatever the reader raises: a file that
fails to read is an `error.IO`, and the error that a generator behind a
[stream] throws is that error.
