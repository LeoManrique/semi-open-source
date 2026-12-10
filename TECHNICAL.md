# sos — Technical Reference

This document covers how is the project designed from a technical perspective.

## Requirements

`sos` assumes that the following CLI tools are already installed:

- `git`: >=2.54
- `gh`: >=2.106

_Older versions might work but are not officially supported_

It also assumes that all the required git credentials are already set up, and gh is logged in. For now only GitHub mirrors are supported.

## sos project

### `.sos/`

Folder that includes the configuration for a semi-open-source project.

### `.sos/include`

Following a format similar to .gitignore, states which files and folders will be included in the source available version.

Later matching lines decide if a specific file or directory stays public or private, even for already excluded parent directories.

To exclude specific patterns use a "!" prefix.

`sos ls` lists which files are (or will be) part of the public mirror based on this configuration.

### `.sos/config.toml`

Set additional configuration about how to publish the repository, like the branch to be published, the mirror, and the project name.

### `.sos/secret-allow`

Allows publishing some secrets by dismissing certain rules in specific files, using the format:

```
<file>:<rule-id>
```

`sos check` always lists what is being let through.

## How a publish works

The files included by the configuration are written into a new git tree, leaving excluded files untouched..
