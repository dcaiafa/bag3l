// Package intrinsic holds the builtins that only the compiler's rewrites call:
// $close_iter (the for statement), $concat (f-strings), $format (format
// expressions) and $home (the ~ of exec literals).
//
// They are declared here under plain names. lib.RegisterAll registers them in
// $global with a $ prefix, which no name in a program can have, so a program
// cannot call them. What they do is tested through the constructs that use
// them: TestForStmt, TestFormattedString and TestFormatExpr in package tests,
// TestExec and TestExecHomeUnknown in package lib. The tests of this package
// pass the arguments that no program can pass.
package intrinsic

//go:generate go run ../../internal/stub/stubgen intrinsic.stubgen
