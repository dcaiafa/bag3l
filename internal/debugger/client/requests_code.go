package client

import (
	"context"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file has the requests about the program as it was compiled, which the debuggee
// answers whatever its state is, except Coroutines (see requests.go for the rules).

// BreakpointLocations lists the statement starts in a range of a source: the places
// a source breakpoint binds to (spec 9.1). A file that is not part of the program has
// none.
func (c *Conn) BreakpointLocations(ctx context.Context, args dap.BreakpointLocationsArguments) ([]dap.BreakpointLocation, error) {
	resp, err := callAs[*dap.BreakpointLocationsResponse](ctx, c, &dap.BreakpointLocationsRequest{
		Request:   dapwire.RequestHeader("breakpointLocations"),
		Arguments: &args,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Breakpoints, nil
}

// Disassemble lists the instructions that args ask for (spec 13.3). An address that
// is outside the function has a filler whose Instruction is "invalid": the
// presentationHint that goes with it is not in go-dap's type.
func (c *Conn) Disassemble(ctx context.Context, args dap.DisassembleArguments) ([]dap.DisassembledInstruction, error) {
	resp, err := callAs[*dap.DisassembleResponse](ctx, c, &dap.DisassembleRequest{
		Request:   dapwire.RequestHeader("disassemble"),
		Arguments: args,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Instructions, nil
}

// Source returns the text of a source file, found by the sourceReference of source,
// or by its path if it has none.
func (c *Conn) Source(ctx context.Context, source dap.Source) (string, error) {
	resp, err := callAs[*dap.SourceResponse](ctx, c, &dap.SourceRequest{
		Request:   dapwire.RequestHeader("source"),
		Arguments: dap.SourceArguments{Source: &source, SourceReference: source.SourceReference},
	})
	if err != nil {
		return "", err
	}
	return resp.Body.Content, nil
}

// LoadedSources lists every file the program was compiled from, with its checksums.
func (c *Conn) LoadedSources(ctx context.Context) ([]dap.Source, error) {
	resp, err := callAs[*dap.LoadedSourcesResponse](ctx, c, &dap.LoadedSourcesRequest{
		Request: dapwire.RequestHeader("loadedSources"),
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Sources, nil
}

// Coroutines asks bag3l/coroutines: the live coroutines of the program, with their
// state and where each is. The program has to be stopped.
func (c *Conn) Coroutines(ctx context.Context) ([]dapwire.CoroutineInfo, error) {
	resp, err := callAs[*dapwire.CoroutinesResponse](ctx, c, &dapwire.CoroutinesRequest{
		Request: dapwire.RequestHeader(dapwire.CmdCoroutines),
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Coroutines, nil
}

// Functions asks bag3l/functions: the functions of Bag3l whose qualified name
// contains filter, and all of them if it is empty.
func (c *Conn) Functions(ctx context.Context, filter string) ([]dapwire.FunctionInfo, error) {
	resp, err := callAs[*dapwire.FunctionsResponse](ctx, c, &dapwire.FunctionsRequest{
		Request:   dapwire.RequestHeader(dapwire.CmdFunctions),
		Arguments: &dapwire.FunctionsArguments{Filter: filter},
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Functions, nil
}

// FunctionAt asks bag3l/functionAt: the innermost function that contains an address
// or a source position.
func (c *Conn) FunctionAt(ctx context.Context, args dapwire.FunctionAtArguments) (dapwire.FunctionInfo, error) {
	resp, err := callAs[*dapwire.FunctionAtResponse](ctx, c, &dapwire.FunctionAtRequest{
		Request:   dapwire.RequestHeader(dapwire.CmdFunctionAt),
		Arguments: args,
	})
	if err != nil {
		return dapwire.FunctionInfo{}, err
	}
	return resp.Body, nil
}

// Packages asks bag3l/packages: the packages of the program, with the names they
// import other packages by and their global variables.
func (c *Conn) Packages(ctx context.Context) ([]dapwire.PackageInfo, error) {
	resp, err := callAs[*dapwire.PackagesResponse](ctx, c, &dapwire.PackagesRequest{
		Request: dapwire.RequestHeader(dapwire.CmdPackages),
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Packages, nil
}
