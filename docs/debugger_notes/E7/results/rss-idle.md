a process that only starts and waits already has 6.2 MB more resident memory than the baseline's (2.3 MB of it anonymous, from the initializers and the bigger runtime tables; the rest pages of the bigger binary, which sits on a tmpfs here, so they are counted as shared memory):

| idle process (`bag3l -c 'sleep(2)'`, median of 7, read after 1 s) | VmRSS | anonymous (heap, stacks) | pages of the binary (the rest) |
|---|---:|---:|---:|
| baseline | 10.1 MB | 4.3 MB | 5.8 MB |
| current | 16.4 MB | 6.6 MB | 9.8 MB |
| difference | +6.2 MB | +2.3 MB | +4.0 MB |
