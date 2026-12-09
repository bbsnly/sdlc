# @bbsnly/sdlc

[sdlc](https://github.com/bbsnly/sdlc) is a delivery loop for
[Claude Code](https://claude.com/claude-code). It takes one user story at a
time through nine gates, and a hook keeps your agent to every one of them.

This package installs the `sdlc` command. It needs Node 18 or newer.

```console
$ npx @bbsnly/sdlc install
```

The installer downloads the native binary for your machine, checks it against
the checksums this package carries, and puts it in `~/.local/bin` (or
`%LOCALAPPDATA%\Programs\sdlc\bin` on Windows). The package has no postinstall
script, so nothing is installed until you ask.

Next steps are in the
[documentation](https://github.com/bbsnly/sdlc/blob/main/docs/getting-started.md).

`sdlc` is open-source software under the
[MIT licence](https://github.com/bbsnly/sdlc/blob/main/LICENSE).
