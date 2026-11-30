-- The scripted nvim-dap sessions of evaluation E6 (README.md). nvim runs it headless, after
-- init.lua, with E6_SCENARIO naming one of the functions at the end. It drives nvim-dap through
-- its own API, as a user's commands and keys do, and checks what nvim-dap ends up with. Every
-- line it writes starts with "[nvim <seconds>]", and every check says PASS or FAIL.
--
-- Environment: E6_SCENARIO, E6_PROG (the absolute path of the program to open), E6_TOKEN (what
-- the user would type at the prompt of the snippet), E6_PORT is used only by run.sh.

local dap = require("dap")
local breakpoints = require("dap.breakpoints")

local PROG = vim.env.E6_PROG
local TOKEN = vim.env.E6_TOKEN
local t0 = vim.uv.hrtime()

local function say(fmt, ...)
  io.stdout:write(string.format("[nvim %6.3fs] %s\n", (vim.uv.hrtime() - t0) / 1e9, string.format(fmt, ...)))
  io.stdout:flush()
end

local failures = 0
local function check(name, ok, detail)
  if ok then
    say("PASS  %s", name)
  else
    failures = failures + 1
    say("FAIL  %s%s", name, detail and (": " .. tostring(detail)) or "")
  end
  return ok
end

-- What nvim-dap tells the user: notifications are the messages of the status line.
local notes = {}
vim.notify = function(msg)
  msg = tostring(msg):gsub("\n", " ")
  notes[#notes + 1] = msg
  say("notify: %s", msg)
end
local function noted(text)
  for _, note in ipairs(notes) do
    if note:find(text, 1, true) then
      return true
    end
  end
  return false
end

-- Waiting runs the event loop, which is what delivers the messages of the debuggee.
local function wait(what, cond, ms)
  local ok = vim.wait(ms or 10000, cond, 10)
  if not ok then
    error("timed out waiting for " .. what)
  end
end

local function session()
  return dap.session()
end

-- request sends a request on the session and returns the error and the body of the response.
local function request(command, args)
  local done, err, resp = false, nil, nil
  session():request(command, args, function(e, r)
    err, resp, done = e, r, true
  end)
  wait("the response to " .. command, function() return done end)
  return err, resp
end

-- line_of returns the line of the first line of code that has the text; the comments at the top of
-- the programs say the text too.
local function line_of(buf, text)
  for i, line in ipairs(vim.api.nvim_buf_get_lines(buf, 0, -1, false)) do
    if not line:match("^%s*//") and line:find(text, 1, true) then
      return i
    end
  end
  error("no line has " .. text)
end

local function breakpoint_at(text)
  local line = line_of(0, text)
  vim.api.nvim_win_set_cursor(0, { line, 0 })
  dap.toggle_breakpoint()
  return line
end

-- The stops that nvim-dap was told of, and the last frame it has shown, so that waiting for
-- a stop waits for a new one.
local stops = {}
dap.listeners.after.event_stopped["e6"] = function(_, body)
  stops[#stops + 1] = body
end
local exception_infos = {}
dap.listeners.after.exceptionInfo["e6"] = function(_, err, resp)
  exception_infos[#exception_infos + 1] = { err = err, resp = resp }
end

local exited_events = {}
dap.listeners.after.event_exited["e6"] = function(_, body)
  exited_events[#exited_events + 1] = body
end

local shown_frame = 0

local function scopes_ready(frame)
  if not frame.scopes then
    return false
  end
  for _, scope in ipairs(frame.scopes) do
    if not scope.expensive and scope.variables == nil then
      return false
    end
  end
  return true
end

-- await_stop waits until the program has stopped anew and nvim-dap has taken in the stop (the
-- stack, the scopes and their variables), and returns the stopped event.
local function await_stop(what)
  local n = #stops
  wait(what, function()
    local s = session()
    return #stops > n
      and s ~= nil
      and s.stopped_thread_id ~= nil
      and s.current_frame ~= nil
      and s.current_frame.id ~= shown_frame
      and scopes_ready(s.current_frame)
  end)
  shown_frame = session().current_frame.id
  local stop = stops[#stops]
  local frame = session().current_frame
  say("stopped: reason=%s thread=%s frame=%s line=%s", stop.reason, tostring(stop.threadId), frame.name, tostring(frame.line))
  return stop
end

-- placed reports whether the cursor is on the line of the frame, in the file of the program: whether
-- nvim-dap showed the user where the program is.
local function placed(frame, file)
  return vim.api.nvim_buf_get_name(0) == (file or PROG) and vim.api.nvim_win_get_cursor(0)[1] == frame.line
end

local function frame_names(thread_id)
  local names = {}
  for _, frame in ipairs(session().threads[thread_id].frames) do
    names[#names + 1] = frame.name
  end
  return table.concat(names, ",")
end

local function scope_named(frame, name)
  for _, scope in ipairs(frame.scopes) do
    if scope.name == name then
      return scope
    end
  end
end

local function values(variables)
  local out = {}
  for _, v in ipairs(variables or {}) do
    out[v.name] = v.value
  end
  return out
end

local function repl_text()
  for _, buf in ipairs(vim.api.nvim_list_bufs()) do
    if vim.bo[buf].filetype == "dap-repl" then
      return table.concat(vim.api.nvim_buf_get_lines(buf, 0, -1, false), "\n")
    end
  end
  return ""
end

-- The user types the token at the prompt of the snippet. The prompt reads the typeahead, which is
-- where a script puts the keys that a person would type.
local function type_token()
  vim.fn.feedkeys(TOKEN .. "\r", "t")
end

local function open_program()
  vim.cmd("edit " .. vim.fn.fnameescape(PROG))
end

-- The snippet does not say that nvim needs a filetype for .b3 files, and nvim-dap picks
-- the configurations of the filetype of the buffer.
local function give_the_filetype()
  vim.filetype.add({ extension = { b3 = "bag3l" } })
  vim.cmd("edit! " .. vim.fn.fnameescape(PROG))
  check("the buffer has the filetype bag3l", vim.bo.filetype == "bag3l", vim.bo.filetype)
end

local function close_session()
  wait("the session to close", function() return session() == nil end)
end

local scenarios = {}

-- The session of the evaluation: attach with the token, a breakpoint, continue, the stack, the
-- scopes, the variables, the three kinds of step, evaluate (in the debug console, on hover and
-- as a watch), a change of a variable, and disconnect. The program is started with the absolute
-- path of its file, so that the paths it reports are the ones of the editor.
function scenarios.main()
  open_program()
  check("a buffer of a .b3 file has no filetype to start with", vim.bo.filetype == "", vim.bo.filetype)
  say("--- :DapContinue in that buffer")
  dap.continue()
  vim.wait(300, function() return false end)
  check("nvim-dap finds no configuration for it", noted("No configuration found"))
  give_the_filetype()

  say("--- a breakpoint, and :DapContinue, which attaches")
  local bp_line = breakpoint_at("var sum = a + b")
  type_token()
  dap.continue()

  local stop = await_stop("the entry stop")
  local s = session()
  check("attach: the program stopped at entry", stop.reason == "entry", stop.reason)
  check("attach: all threads stopped, thread 1", stop.allThreadsStopped == true and stop.threadId == 1)
  check("entry: the frame is main", s.current_frame.name == "main", s.current_frame.name)
  check("entry: nvim-dap showed the stop in the file", placed(s.current_frame))
  local bps = breakpoints.get()[vim.api.nvim_get_current_buf()]
  check("the breakpoint was verified, on the line asked for",
    bps ~= nil and #bps == 1 and bps[1].state ~= nil and bps[1].state.verified == true and bps[1].state.line == bp_line,
    bps and bps[1] and vim.inspect(bps[1].state))

  say("--- continue to the breakpoint")
  dap.continue()
  stop = await_stop("the breakpoint")
  s = session()
  local thread = stop.threadId
  check("continue: stopped at the breakpoint", stop.reason == "breakpoint", stop.reason)
  check("the stop names the breakpoint", vim.deep_equal(stop.hitBreakpointIds, { 1 }), vim.inspect(stop.hitBreakpointIds))
  check("the stop is in add, on the line of the breakpoint", s.current_frame.name == "add" and s.current_frame.line == bp_line)
  check("nvim-dap showed the stop in the file", placed(s.current_frame))

  say("--- the stack, the scopes and the variables")
  check("stack: add, main, <program>", frame_names(thread) == "add,main,<program>", frame_names(thread))
  local names = {}
  for _, scope in ipairs(s.current_frame.scopes) do
    names[#names + 1] = scope.name
  end
  check("scopes: Locals, Captures, Globals, IL Stack, Registers",
    table.concat(names, ",") == "Locals,Captures,Globals,IL Stack,Registers", table.concat(names, ","))
  local locals = scope_named(s.current_frame, "Locals")
  local vars = values(locals.variables)
  check("variables: the parameters a and b", vars.a == "1" and vars.b == "2", vim.inspect(vars))
  local err, il = request("variables", { variablesReference = scope_named(s.current_frame, "IL Stack").variablesReference })
  check("variables: an expensive scope, asked for on demand", err == nil and #il.variables > 0)

  say("--- up the stack: the caller, and a list in it")
  dap.up()
  wait("main to be the current frame", function()
    return session().current_frame.name == "main" and scopes_ready(session().current_frame)
  end)
  s = session()
  check("up: nvim-dap showed the call in main", placed(s.current_frame))
  vars = s.current_frame.scopes[1].variables
  local xs
  for _, v in ipairs(vars) do
    if v.name == "xs" then
      xs = v
    end
  end
  check("variables: xs is a list with three elements", xs ~= nil and xs.variablesReference ~= 0 and xs.indexedVariables == 3, vim.inspect(xs))
  err, il = request("variables", { variablesReference = xs.variablesReference, filter = "indexed", start = 1, count = 2 })
  check("variables: a page of the list (start 1, count 2)",
    err == nil and #il.variables == 2 and il.variables[1].value == "20" and il.variables[2].value == "30", vim.inspect(il))
  dap.down()
  wait("add to be the current frame again", function()
    return session().current_frame.name == "add" and scopes_ready(session().current_frame)
  end)
  s = session()

  say("--- evaluate: in the debug console, on hover, as a watch, and changing a variable")
  local repl = require("dap.repl")
  repl.open()
  repl.execute("a + b")
  wait("the console to show the result", function() return repl_text():find("\n3", 1, true) ~= nil end)
  check("repl: a + b is 3", true)
  for _, context in ipairs({ "hover", "watch" }) do
    err, il = request("evaluate", { expression = "a", context = context, frameId = s.current_frame.id })
    check("evaluate (" .. context .. "): a is 1", err == nil and il.result == "1", vim.inspect(il))
  end
  err, il = request("evaluate", { expression = "a +", context = "repl", frameId = s.current_frame.id })
  check("evaluate: an expression that does not compile is an error with a position",
    err ~= nil and tostring(err):find("compile error", 1, true) ~= nil, tostring(err))
  err = request("setVariable", { variablesReference = locals.variablesReference, name = "a", value = "40" })
  check("setVariable: a = 40", err == nil, tostring(err))
  err, il = request("evaluate", { expression = "a + b", context = "watch", frameId = s.current_frame.id })
  check("evaluate (watch): a + b is now 42", err == nil and il.result == "42", vim.inspect(il))

  say("--- the three kinds of step")
  dap.step_into()
  stop = await_stop("step into")
  check("step into: stopped for a step, on the next line, in add",
    stop.reason == "step" and session().current_frame.name == "add" and session().current_frame.line == bp_line + 1)
  check("nvim-dap showed the step in the file", placed(session().current_frame))
  dap.step_out()
  stop = await_stop("step out")
  check("step out: stopped for a step, in main", stop.reason == "step" and session().current_frame.name == "main")
  local main_line = session().current_frame.line
  dap.step_over()
  stop = await_stop("step over")
  check("step over: stopped for a step, in main, on a later line",
    stop.reason == "step" and session().current_frame.name == "main" and session().current_frame.line > main_line)
  vars = values(session().current_frame.scopes[1].variables)
  check("the change of a is in the program: total is 42", vars.total == "42", vim.inspect(vars))
  check("the output of the program reached the debug console", repl_text():find("start", 1, true) ~= nil)

  say("--- disconnect: the program goes on without us")
  dap.disconnect()
  close_session()
  check("disconnect: the session is closed", session() == nil)
  say("--- the debug console")
  io.stdout:write(repl_text() .. "\n")
end

-- The program is started with a relative path, as a user would type it. The debuggee reports the
-- files of the program as they were named, so the paths of its frames are relative, and
-- nvim-dap, which takes a path for an absolute one, cannot find the file. EXPECT-BROKEN lines
-- assert what happens today, and fail when that is no longer so: then the finding is fixed.
function scenarios.relative()
  open_program()
  give_the_filetype()
  local bp_line = breakpoint_at("var sum = a + b")
  type_token()
  dap.continue()
  local stop = await_stop("the entry stop")
  local s = session()
  check("the entry stop arrives", stop.reason == "entry")
  check("the path of the frame is relative", s.current_frame.source.path == "prog.b3", s.current_frame.source.path)
  check("EXPECT-BROKEN: nvim-dap does not show the stop in the file", not placed(s.current_frame))
  check("EXPECT-BROKEN: nvim-dap tells the user it could not place the frame", noted("Invalid cursor line"))
  local bps = breakpoints.get()[vim.fn.bufnr(PROG)]
  check("the breakpoint, sent with the absolute path, was bound to the relative file",
    bps ~= nil and bps[1].state ~= nil and bps[1].state.verified == true and bps[1].state.line == bp_line, bps and vim.inspect(bps[1].state))
  dap.continue()
  stop = await_stop("the breakpoint")
  check("the breakpoint is hit", stop.reason == "breakpoint" and session().current_frame.name == "add")
  dap.disconnect()
  close_session()
end

-- The same, with sourceReferences in the configuration (a change to the snippet): the debuggee
-- gives every source a reference, and nvim-dap loads the text from it into a buffer of its own.
function scenarios.srcref()
  open_program()
  give_the_filetype()
  local program = table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), "\n")
  breakpoint_at("var sum = a + b")
  type_token()
  dap.continue()
  local stop = await_stop("the entry stop")
  local frame = session().current_frame
  check("the entry stop arrives", stop.reason == "entry")
  check("the frame has a sourceReference", (frame.source.sourceReference or 0) > 0, vim.inspect(frame.source))
  local name = vim.api.nvim_buf_get_name(0)
  check("nvim-dap showed the stop in a buffer of the debuggee's text", name:find("^dap%-src://") ~= nil, name)
  -- (nvim-dap leaves an empty last line in a buffer that it fills from a text that ends with a newline.)
  check("the text of that buffer is the program", vim.trim(table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), "\n")) == vim.trim(program))
  check("the cursor is on the line of the frame", vim.api.nvim_win_get_cursor(0)[1] == frame.line)
  dap.disconnect()
  close_session()
end

-- Two files whose recorded paths end alike, main.b3 and p/main.b3 (E3 finding N12): an editor names
-- them by absolute paths, and the absolute path of the second ends like both. broken says whether
-- the debuggee was given a relative path (the recorded paths are relative: the finding) or an
-- absolute one (they are not).
local function ambiguous(broken)
  local dir = vim.fn.fnamemodify(PROG, ":h")
  open_program()
  give_the_filetype()
  local main_buf = vim.api.nvim_get_current_buf()
  breakpoint_at("print(p.name())")
  local p_file = dir .. "/p/main.b3"
  vim.cmd("edit " .. vim.fn.fnameescape(p_file))
  vim.bo.filetype = "bag3l"
  local p_buf = vim.api.nvim_get_current_buf()
  breakpoint_at('return "p"')
  vim.cmd("buffer " .. main_buf)

  type_token()
  dap.continue()
  local stop = await_stop("the entry stop")
  check("the entry stop arrives", stop.reason == "entry")
  wait("both breakpoints to be answered", function()
    local b = breakpoints.get()
    return b[main_buf] and b[main_buf][1].state and b[p_buf] and b[p_buf][1].state
  end)
  local main_state, p_state = breakpoints.get()[main_buf][1].state, breakpoints.get()[p_buf][1].state
  say("main.b3 state: %s", vim.inspect(main_state, { newline = " ", indent = "" }))
  say("p/main.b3 state: %s", vim.inspect(p_state, { newline = " ", indent = "" }))
  check("the breakpoint in main.b3 was verified", main_state.verified == true)
  if broken then
    check("EXPECT-BROKEN: the breakpoint in p/main.b3 was not verified (N12)", p_state.verified == false)
    check("EXPECT-BROKEN: the debuggee says the name is ambiguous", (p_state.message or ""):find("ambiguous", 1, true) ~= nil, p_state.message)
  else
    check("the breakpoint in p/main.b3 was verified", p_state.verified == true, vim.inspect(p_state))
    dap.continue()
    stop = await_stop("the breakpoint in p/main.b3")
    check("the program stopped in p/main.b3", stop.reason == "breakpoint" and session().current_frame.name == "name", session().current_frame.name)
  end
  dap.disconnect()
  close_session()
end

function scenarios.ambiguous()
  ambiguous(true)
end

function scenarios.ambiguous_absolute()
  ambiguous(false)
end

-- A program that ends with a runtime error: the stop at the error, what nvim-dap asks for on its
-- own (the exception), and the end of the program by the error, which the debuggee reports to
-- the client that is attached.
function scenarios.exception()
  open_program()
  give_the_filetype()
  local fail_line = line_of(0, "print(10 / zero)")
  type_token()
  dap.continue()
  local stop = await_stop("the entry stop")
  check("the entry stop arrives", stop.reason == "entry")
  dap.continue()
  stop = await_stop("the error")
  check("the program stopped for an exception", stop.reason == "exception", stop.reason)
  check("the stop says what the error is", stop.description == "runtime error" and stop.text == "divide by zero", vim.inspect(stop))
  check("nvim-dap showed the stop on the line of the error", placed(session().current_frame) and session().current_frame.line == fail_line)
  wait("exceptionInfo", function() return #exception_infos > 0 end)
  local info = exception_infos[1]
  check("nvim-dap asked for exceptionInfo on its own, and got it",
    info.err == nil and info.resp.exceptionId == "runtime" and info.resp.details.message == "divide by zero", vim.inspect(info))
  say("--- continue: the program ends with the error")
  dap.continue()
  close_session()
  check("nvim-dap was told that the program exited with status 1",
    #exited_events == 1 and exited_events[1].exitCode == 1, vim.inspect(exited_events))
  check("the session ended by itself, on terminated", session() == nil)
  check("the output of the program reached the debug console", repl_text():find("before", 1, true) ~= nil)
  check("the report of the error reached the debug console", repl_text():find("divide by zero", 1, true) ~= nil)
  say("--- the debug console")
  io.stdout:write(repl_text() .. "\n")
end

-- The same program, and the end of the session by terminate, which is what a client sends to end
-- a program that it started (and what nvim-dap's :DapTerminate does). The "unix" session is this one,
-- over a Unix socket.
local function terminate_flow()
  if vim.env.E6_PIPE and vim.env.E6_PIPE ~= "" then
    check("the adapter is a pipe", dap.adapters.bag3l.type == "pipe", dap.adapters.bag3l.type)
  end
  open_program()
  give_the_filetype()
  type_token()
  dap.continue()
  await_stop("the entry stop")
  dap.continue()
  local stop = await_stop("the error")
  check("the program stopped for an exception", stop.reason == "exception", stop.reason)
  dap.terminate()
  close_session()
  check("terminate: the session ended", noted("Session terminated"))
  check("the debuggee did not forward a report of the termination the client asked for",
    repl_text():find("divide by zero", 1, true) == nil)
end
scenarios.terminate = terminate_flow
scenarios.unix = terminate_flow

-- A coroutine is a thread for a DAP client: the program stops in the function of a coroutine that
-- is not the main one, and the client has to follow it.
function scenarios.coroutine()
  open_program()
  give_the_filetype()
  local bp_line = breakpoint_at("var doubled = n * 2")
  type_token()
  dap.continue()
  await_stop("the entry stop")
  dap.continue()
  local stop = await_stop("the breakpoint in the coroutine")
  local s = session()
  check("the program stopped at the breakpoint", stop.reason == "breakpoint", stop.reason)
  check("the thread is not the main one, and nvim-dap follows it",
    stop.threadId ~= 1 and s.stopped_thread_id == stop.threadId, vim.inspect({ stop.threadId, s.stopped_thread_id }))
  check("the frame is worker, on the line of the breakpoint", s.current_frame.name == "worker" and s.current_frame.line == bp_line)
  check("nvim-dap showed the stop in the file", placed(s.current_frame))
  local err, resp = request("threads", {})
  local names = {}
  for _, thread in ipairs(resp.threads) do
    names[#names + 1] = thread.id .. ":" .. thread.name
  end
  say("threads: %s", table.concat(names, " "))
  check("threads: main and the coroutine", err == nil and #resp.threads == 2 and resp.threads[1].name == "main")
  check("the stack of the coroutine is worker first", frame_names(stop.threadId):find("^worker") ~= nil, frame_names(stop.threadId))
  dap.continue()
  close_session()
  check("the program ended and the session with it", session() == nil)
end

-- Detaching from a program that goes on, and attaching to it again: the second client finds the
-- program running, and pauses it.
function scenarios.reattach()
  open_program()
  give_the_filetype()
  type_token()
  dap.continue()
  local stop = await_stop("the entry stop")
  check("the first client stopped at entry", stop.reason == "entry")
  dap.disconnect()
  close_session()
  check("the first client disconnected", session() == nil)

  say("--- a second client attaches to the program, which is running now")
  type_token()
  dap.continue()
  wait("the second session to be configured", function()
    return session() ~= nil and session().initialized == true
  end)
  check("the second session is attached, and the program was not stopped for it", session().stopped_thread_id == nil)

  -- :DapPause asks which thread to pause. nvim-dap asks the program for its threads only after a
  -- stopped or a thread event, and the program had neither for this client: the list is empty.
  local offered
  local select = vim.ui.select
  vim.ui.select = function(items, _, on_choice)
    offered = #items
    on_choice(nil)
  end
  dap.pause()
  wait("the question of :DapPause", function() return offered ~= nil end)
  vim.ui.select = select
  check("EXPECT-BROKEN: :DapPause has no thread to offer after attaching to a program that runs", offered == 0, offered)
  dap.pause(1)
  stop = await_stop("the pause")
  local s = session()
  check("pause: the program stopped for a pause", stop.reason == "pause", stop.reason)
  local top = s.threads[stop.threadId].frames[1]
  check("the top of the stack is the native function sleep, with no source",
    top.name == "sleep" and top.source == nil, vim.inspect(top))
  check("the caller is main", s.current_frame.name == "main", s.current_frame.name)
  dap.terminate()
  close_session()
  check("terminate: the session ended", session() == nil)
end

local name = vim.env.E6_SCENARIO or "main"
local ok, err = pcall(function()
  local run = scenarios[name]
  assert(run, "no scenario " .. name)
  run()
end)
if not ok then
  failures = failures + 1
  say("ERROR %s", tostring(err))
end
say("%s: %s", name, failures == 0 and "all checks passed" or (failures .. " failed"))
vim.cmd(failures == 0 and "qa!" or "cquit 1")
