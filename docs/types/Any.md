---
name: Any
summary: Stands for a value of any type in the signature of a function.
keywords: [any, anything, nullable, optional, nil]
related: [type_of, len, has]
---

`Any` is not a value, nor the type of one: a program cannot name it. It appears
in the signatures of the builtins, and it means that the parameter takes a value
of any type: [list.find], declared as `func find(l List, v Any) Any`, looks for
any value `v` in a list.

## Nil

A parameter written `Any` does not take nil: a call with nil is a fault. A
parameter written `Any?` takes every value, and nil as well. The `?` can follow
any type in a signature, as in `Str?` or `Iter?`, and has the same meaning:
the value can be nil. What a function does with a nil argument is said in its
documentation: [len] takes `Any?` and gives 0 for nil.

```b3
import "list"

print(len(nil))
print(len([1, 2]))
print(list.find([1, 2, 3], 2))
```
```output
0
2
1
```

## Many values

`...Any` at the end of a parameter list stands for any number of values of any
type, which a call gives as separate arguments: `print(1, "a", nil)` has three.
As a return type, `...Any` means that the function gives back several values.
A return type of `Any` says nothing about the type, so the documentation of
the function says what comes back.

## The types of values

These are the builtin value types, and `Any` is every one of them:

- [Str] holds text.
- [Int] holds an integer, and [Float] a floating-point number.
- [Bool] is `true` or `false`.
- [List] holds an ordered sequence of values.
- [Map] holds key-value pairs.
- [Iter] is a sequence of values produced one at a time, such as the result of
  `range`.
- [Reader] and [Writer] are streams of bytes that a program reads from and
  writes to, such as a file.
- [Callable] is anything a program can call, such as a function.
- [Regex] is a compiled regular expression.
- [Func] is a function.
- [Type] is a type, such as `Int`.
- [Nil] is the type of `nil`, the absence of a value.

`Any` also covers the types that packages declare, such as [file.File] and
[time.Time], and those that a program creates with [Type].

[type_of] returns the type of a value, which is a value as well.
