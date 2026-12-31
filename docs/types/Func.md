---
name: Func
summary: Represents a function, whether the program declares it or the library provides it.
keywords: [function, closure, lambda, builtin]
related: [Callable, Type, type_of, narg, args]
---

`Func` is the type of the functions: those that a program declares with `func`,
closures, lambdas and the builtins of the library all have it. How functions are
written and called is on the page of [Callable].

```b3
func add(a, b) {
  return a + b
}

print(type_of(add))
print(type_of(&x -> x) == Func, type_of(len) == Func)
```
```output
Func
true true
```

A function is not the only value that can be called: a writer such as a buffer,
an error type, a type such as `Int` and a value of a type that a program created
with `call` can be too, and none of them is a `Func`. A signature that takes any
of them says [Callable].

```b3
print(type_of(Int) == Func, type_of(Int))
```
```output
false Type
```
