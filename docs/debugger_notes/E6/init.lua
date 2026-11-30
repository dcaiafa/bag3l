-- The nvim configuration of the headless sessions of evaluation E6 (README.md).
--
-- Everything between the two markers is the snippet of docs/debugger.md section 13.6,
-- character for character, except that run.sh rewrites the port when 4711 is taken. The
-- lines around it are what a user's configuration would also have, and what the sessions need
-- (where nvim-dap is, the log, and the one option a session sets through the environment).

vim.opt.runtimepath:append(vim.env.NVIM_DAP_DIR)
local dap = require("dap")
dap.set_log_level("DEBUG") -- nvim-dap's own log (stdpath("log")/dap.log) has every message.

-- BEGIN spec 13.6
dap.adapters.bag3l = { type = "server", host = "127.0.0.1", port = 4711 }
dap.configurations.bag3l = {{
  type = "bag3l", request = "attach", name = "Attach",
  token = function() return vim.fn.inputsecret("token: ") end,
  stopOnEntry = true, forwardOutput = true,
}}
-- END spec 13.6

-- The session that tries sourceReferences changes the configuration, which the snippet does
-- not do: a deviation. (session.lua gives .b3 files the filetype bag3l, which the snippet does
-- not say a user needs: see README.md.)
if vim.env.E6_SOURCE_REFERENCES == "1" then
  dap.configurations.bag3l[1].sourceReferences = true
end

-- The "unix" session reaches the debuggee through a Unix socket, which nvim-dap calls a pipe adapter:
-- a deviation from the snippet, which is for a port.
if vim.env.E6_PIPE and vim.env.E6_PIPE ~= "" then
  dap.adapters.bag3l = { type = "pipe", pipe = vim.env.E6_PIPE }
end
