# Dotfiles

A [flamconf](https://github.com/capitnflam/flamconf) registry. Each folder
with a `module.yaml` is a module; `registry.yaml` names the registry.

```sh
flamconf list           # the modules in this registry
flamconf install git    # install one, answering its questions once
flamconf status         # check the installed files
```

To add a module, make a folder with a `module.yaml` and the files it
installs. See the
[registry reference](https://github.com/capitnflam/flamconf/blob/main/docs/registry.md).
