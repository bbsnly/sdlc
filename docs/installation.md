# Installation

- [Introduction](#introduction)
- [Requirements](#requirements)
- [Installing the command](#installing-the-command)
- [Adding the plugin](#adding-the-plugin)
- [Other ways to install](#other-ways-to-install)
  - [Installer scripts](#installer-scripts)
  - [Downloading by hand](#downloading-by-hand)
  - [Building from source](#building-from-source)
- [Checking it worked](#checking-it-worked)
- [Updating](#updating)
- [Uninstalling](#uninstalling)

## Introduction

`sdlc` comes in two parts. The `sdlc` command keeps the loop's records and
enforces its rules. The Claude Code plugin brings the `/sdlc:next` skill, the
agents that do the work and the hooks that call the command. The loop needs
both.

Installing them takes about two minutes. With no terminal, see
[Claude Desktop](claude-desktop.md) instead.

## Requirements

| You need | Which |
| --- | --- |
| Claude Code | 2.1.309 or newer, in a terminal or in Claude Desktop |
| git | 2.17 or newer. On Windows, [Git for Windows](https://git-scm.com/download/win); WSL is not needed |
| An operating system | macOS on Apple silicon, Linux, or Windows 10 or newer |
| Node | 18 or newer, only for the one-line install |

There is no prebuilt `sdlc` for an Intel Mac. The installers say so and stop;
[build it from source](#building-from-source) there.

## Installing the command

One line works on macOS, Linux and Windows:

```console
$ npx @bbsnly/sdlc install
```

It downloads the `sdlc` built for your machine, checks it against the
checksums the package carries, and puts it in `~/.local/bin` (on Windows,
`%LOCALAPPDATA%\Programs\sdlc\bin`). It does not change your `PATH`. If the
directory is not on it, the installer prints the lines to add. Add them and open
a new terminal.

## Adding the plugin

You add the plugin yourself, by typing these two lines into Claude Code:

```text
/plugin marketplace add bbsnly/sdlc
/plugin install sdlc@sdlc
```

The repository is its own marketplace. The plugin downloads its own copy of
`sdlc` the first time a session starts, so it works even before you install the
command.

In the Code tab of Claude Desktop, typing `/plugin` does not add a plugin. Use
Desktop's plugin browser instead; [Claude Desktop](claude-desktop.md) shows how.

Adding the plugin changes nothing for your other work: in a project without
`sdlc`, the plugin does nothing.

## Other ways to install

Every route below gives you the same `sdlc`.

### Installer scripts

Without Node, a script does the same job. On macOS and Linux:

```console
$ curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/bbsnly/sdlc/main/install.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/bbsnly/sdlc/main/install.ps1 | iex
```

The Windows script also adds its directory to your user `PATH`. Set
`$env:SDLC_NO_PATH = '1'` first if you would rather manage that yourself.

To choose a version or a directory, pass `--version` and `--dir` to the npm
installer, or set `SDLC_VERSION` and `SDLC_INSTALL_DIR` for any of the three:

```console
$ npx @bbsnly/sdlc install --version 0.8.0 --dir ~/bin
```

### Downloading by hand

Every [release](https://github.com/bbsnly/sdlc/releases) carries an archive
for each platform and a `checksums.txt`. Download both, then check one against
the other before you unpack it. On macOS or Linux:

```console
$ grep " sdlc_0.8.0_darwin_arm64.tar.gz\$" checksums.txt | shasum -a 256 -c -
```

If it prints anything but `OK`, delete the archive. Otherwise put the `sdlc`
inside in a directory on your `PATH`. On macOS, download with `curl`: macOS
blocks a file a browser downloaded the first time it runs.

### Building from source

With Go 1.26 or newer:

```console
$ go install github.com/bbsnly/sdlc/cmd/sdlc@latest
```

Go puts the command in its own `bin` directory, so check that is on your
`PATH`.

## Checking it worked

Open a new terminal and run:

```console
$ sdlc version
```

If it prints a version, you are done. If not, look back at what the installer
said about your `PATH`. Then set up a project with
[Getting started](getting-started.md#setting-up-a-project). Inside one,
`sdlc doctor` checks the rest and prints the fix beneath anything it dislikes.

## Updating

Update the command and the plugin together. Run the installer again, asking
npm for the newest package:

```console
$ npx @bbsnly/sdlc@latest install
```

Then type this in Claude Code and restart it:

```text
/plugin update sdlc@sdlc
```

Until you restart, Claude Code keeps running the old hooks and nothing says
so. On Windows, close anything running `sdlc.exe` first.

A release with breaking changes has a guide. If you are jumping several
releases, follow each guide in turn, oldest first:

- [0.5.0 to 0.6.1](migrations/v0.5.0-to-v0.6.1.md)
- [0.6.1 to 0.7.1](migrations/v0.6.1-to-v0.7.1.md)
- [0.7.1 to 0.8.0](migrations/v0.7.1-to-v0.8.0.md)

## Uninstalling

Delete the command: `rm ~/.local/bin/sdlc` on macOS and Linux. On Windows,
delete the `%LOCALAPPDATA%\Programs\sdlc\bin` directory, even if it is
already off your `PATH`: the plugin looks there regardless. Remove the plugin in
Claude Code:

```text
/plugin uninstall sdlc@sdlc
```

A project's `.sdlc/` directory is yours. Nothing removes it.
