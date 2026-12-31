---
name: Writer
summary: Represents a destination of bytes that a program writes to, such as a file or the standard output.
keywords: [output, stdout, stderr, write, sink, file, buffer]
related: [io.out, io.err, file.create, file.File, buf.Buffer, io.ReadWriter, exec.with_stderr, encoding/csv.encode]
---

A writer is a destination of bytes: a file, a buffer in memory, the standard
output. A program does not call a method on it to write. It calls the writer
itself, with the [Reader] that has the data, and the writer copies everything
that the reader gives into the destination.

## Calling a writer

A writer is a function of one argument. The argument is anything that a
`Reader` parameter accepts, which includes a string, and the call returns the
number of bytes that it wrote. A call with another number of arguments, or with
a value that is not a reader, is a fault. When all is written, the call closes a
reader that has something to release, such as a file. A call of a file does not
close the reader that the program passes to it.

```b3
import "buf"

var b = buf.Buffer()
print(b("hello "))
print(b(stream(["a", "b"])))

print(read(b) == "hello a\nb\n")
```
```output
6
4
true
```

The buffer is a reader as well, so what was written to it can be read back.

A write to a file that fails raises an `error.IO`.

## Which values are writers

| Value | Made by |
| --- | --- |
| a file | [file.create], [file.open], [file.create_temp] |
| a buffer | [buf.Buffer] |
| the standard output | [io.out] |
| the standard error | [io.err] |
| a writer that converts the line endings of another one | [io.from_crlf] of a writer |
| a value that reads and writes another one, without its carriage returns | [io.from_crlf] of a buffer or a file, an [io.ReadWriter] |

A file that was opened only for reading is a writer too, and writing to it
raises an `error.IO`.

`v is Writer` is true for the values of this table, and a parameter written
`Writer` takes these and no others; one written `Writer?` takes `nil` as well. A
string can be read and not written to, so it is not a writer. Nor is a value of a
type that a program created: there is no [trait][Type] that makes one, and a
[buf.Buffer] can collect what is written instead.

```b3
import "buf"
import "io"

print(buf.Buffer() is Writer, io.err() is Writer, "a" is Writer)
print(type_of(buf.Buffer()), type_of(io.out()))
print(type_of(io.from_crlf(buf.Buffer())), type_of(io.from_crlf(io.out())))
```
```output
true true false
buf.Buffer Writer
io.ReadWriter Writer
```

[exec.with_stderr] takes a writer for the standard error of a process, and
[encoding/csv.encode] one for its output, which is the standard output when it
is left out:

```b3
import "buf"
import "encoding/csv"
import "str"

var out = buf.Buffer()
csv.encode([["name", "n"], ["ann", 3]], out)

for line in str.lines(out) {
  print(line)
}
```
```output
name,n
ann,3
```

## The standard output

[print] writes to the standard output, and so does a call to the writer of
[io.out]. That one is the way to write bytes that are not a line, or the bytes
of a reader, such as a file, without holding them all. `io.out(r)` writes the
reader `r` to it, and returns the writer, so `x | io.out` writes `x`.

```b3
import "io"

var out = io.out()
print(out("hello\n"))
out(stream(["a", "b"]))
"piped\n" | io.out
```
```output
hello
6
a
b
piped
```

[io.err] is the same for the standard error.

## Writing to a file

A file from [file.create] is a writer. This program writes to one, closes it,
and reads the file back with [file.read_all]:

```b3
import "file"
import "path/filepath"

var dir = filepath.mkdir_temp()
var path = filepath.join(dir, "out.txt")

var f = file.create(path)
print(f("hello"))
close(f)
print(file.read_all(path))

filepath.remove_all(dir)
```
```output
5
hello
```

[file.write_to] creates a file with the contents of a reader in one call.

## Capturing the standard error of a command

[exec.with_stderr] sends the standard error of a process to a writer, here a
buffer, instead of leaving it with the program's own:

```b3
import "buf"
import "exec"

var errors = buf.Buffer()
var p = exec.exec(["sh", "-c", "echo oops >&2; echo fine"])
print(read(exec.with_stderr(p, errors)) == "fine\n")
print(read(errors) == "oops\n")
```
```output
true
true
```
