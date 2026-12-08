Add a `hasTool` template helper to flamconf. `{{ if hasTool "rg" }}...{{ end }}` is true when a program with that name can be found on the PATH of the machine flamconf runs on, and false otherwise. Like the other template helpers, it must work everywhere templates are filled (file templates, dests and variable defaults), and `flamconf lint` must accept templates that use it.

Finish the change in this repository's working tree (committing on the current branch is fine). Don't push anything.
